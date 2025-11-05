terraform {
  required_version = ">= 1.6.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0"
    }
    archive = {
      source  = "hashicorp/archive"
      version = ">= 2.4"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

locals {
  table_name = "${var.project_name}-shorturls"
}

resource "aws_dynamodb_table" "shorturls" {
  name         = local.table_name
  billing_mode = "PAY_PER_REQUEST"

  hash_key = "pk"

  attribute {
    name = "pk"
    type = "S"
  }

  # GSI for domain listing with sharded key
  global_secondary_index {
    name               = "GSI_DomainShard"
    hash_key           = "domainShard"
    range_key          = "createdAt"
    projection_type    = "INCLUDE"
    non_key_attributes = ["alias", "longUrl", "domain"]
    read_capacity      = 0
    write_capacity     = 0
  }

  attribute { name = "domainShard" type = "S" }
  attribute { name = "createdAt"   type = "S" }

  tags = var.tags
}

# IAM for Lambda
resource "aws_iam_role" "lambda_exec" {
  name               = "${var.project_name}-lambda-exec"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

data "aws_iam_policy_document" "lambda_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals { type = "Service" identifiers = ["lambda.amazonaws.com"] }
  }
}

resource "aws_iam_role_policy" "lambda_policy" {
  name   = "${var.project_name}-lambda-policy"
  role   = aws_iam_role.lambda_exec.id
  policy = data.aws_iam_policy_document.lambda_policy.json
}

data "aws_iam_policy_document" "lambda_policy" {
  statement {
    actions   = ["dynamodb:PutItem", "dynamodb:TransactWriteItems"]
    resources = [aws_dynamodb_table.shorturls.arn]
  }
  statement {
    actions   = ["logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["*"]
  }
}

# Package path placeholder; build artifact expected at ../services/write/bootstrap.zip
resource "aws_lambda_function" "write" {
  function_name = "${var.project_name}-create"
  role          = aws_iam_role.lambda_exec.arn
  handler       = "bootstrap"
  runtime       = "provided.al2023"
  filename      = "${path.module}/../services/write/bootstrap.zip"
  source_code_hash = filebase64sha256("${path.module}/../services/write/bootstrap.zip")
  environment {
    variables = {
      TABLE_NAME = aws_dynamodb_table.shorturls.name
    }
  }
}

# API Gateway HTTP API for POST /api/v1/short-urls
resource "aws_apigatewayv2_api" "http" {
  name          = "${var.project_name}-api"
  protocol_type = "HTTP"
}

resource "aws_apigatewayv2_integration" "write" {
  api_id                 = aws_apigatewayv2_api.http.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.write.invoke_arn
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "create" {
  api_id    = aws_apigatewayv2_api.http.id
  route_key = "POST /api/v1/short-urls"
  target    = "integrations/${aws_apigatewayv2_integration.write.id}"
}

resource "aws_lambda_permission" "api_invoke" {
  statement_id  = "AllowAPIGatewayInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.write.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.http.execution_arn}/*/*"
}

# CloudFront + Function placeholders (not fully wired in MVP)
