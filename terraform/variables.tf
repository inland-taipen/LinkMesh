variable "project_name" { type = string default = "tinyurl" }
variable "aws_region"   { type = string default = "us-east-1" }
variable "tags"         { type = map(string) default = { app = "tinyurl" } }
