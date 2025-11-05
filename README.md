# TinyURL System (AWS)

MVP implementation of a scalable URL shortener on AWS.

- Write path: API Gateway → Lambda (Go) → DynamoDB (TransactWriteItems) for uniqueness
- Read path: CloudFront → origin (Lambda/API) → DynamoDB with caching
- Multi-tenant: per-tenant alias namespace, optional custom domains

## Components
- terraform/: DynamoDB, API Gateway + Lambda (Create), CloudFront + Function (redirect), IAM
- services/write/: Go Lambda for Create Short URL API
- services/redirect/: CloudFront Function JavaScript for redirects (pass-through in MVP)

## Quick start
1) Install Terraform >= 1.6 and Go >= 1.21; configure AWS credentials
2) Review terraform/variables.tf and set values
3) terraform init/plan/apply in terraform/

## API
POST /api/v1/short-urls
Request:
{
  "longUrl": "https://example.com/a?b=c",
  "customDomain": "go.customer.com",
  "customAlias": "promo-2025",
  "ttlSeconds": 2592000,
  "metadata": {"campaign": "bf"},
  "idempotencyKey": "uuid-..."
}

Response 201:
{
  "alias": "xY3Ab9",
  "shortUrl": "https://go.customer.com/xY3Ab9",
  "longUrl": "https://example.com/a?b=c",
  "expiresAt": "2025-12-31T23:59:59Z"
}

GET /{alias} (via CloudFront) → 302 to longUrl (handled by origin in MVP)

## Notes
- Table PK: pk = tenantId#alias
- GSI: domainShard = tenantId#domain#shardN (avoid hot partitions)
- Extend later to Global Tables and ECS workers for 100K/s writes
