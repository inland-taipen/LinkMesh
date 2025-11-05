package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type CreateRequest struct {
	LongURL        string            `json:"longUrl"`
	CustomDomain   string            `json:"customDomain"`
	CustomAlias    string            `json:"customAlias"`
	TTLSeconds     int64             `json:"ttlSeconds"`
	Metadata       map[string]string `json:"metadata"`
	IdempotencyKey string            `json:"idempotencyKey"`
}

type CreateResponse struct {
	Alias     string `json:"alias"`
	ShortURL  string `json:"shortUrl"`
	LongURL   string `json:"longUrl"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

var (
	db        *dynamodb.Client
	tableName string
)

func init() {
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		panic(err)
	}
	db = dynamodb.NewFromConfig(cfg)
	tableName = os.Getenv("TABLE_NAME")
}

func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	if req.RequestContext.HTTP.Method != "POST" {
		return resp(405, map[string]string{"error": "method not allowed"}), nil
	}
	var cr CreateRequest
	if err := json.Unmarshal([]byte(req.Body), &cr); err != nil {
		return resp(400, map[string]string{"error": "invalid json"}), nil
	}
	if _, err := url.ParseRequestURI(cr.LongURL); err != nil {
		return resp(400, map[string]string{"error": "invalid longUrl"}), nil
	}

	tenantID := req.RequestContext.AccountID
	if tenantID == "" {
		tenantID = "tenant-default"
	}

	alias := cr.CustomAlias
	if alias == "" {
		alias = randomAlias(8)
	}
	if !isValidAlias(alias) {
		return resp(400, map[string]string{"error": "invalid alias"}), nil
	}

	domain := cr.CustomDomain
	if domain == "" {
		domain = fmt.Sprintf("%s.example.link", tenantID)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	domainShard := fmt.Sprintf("%s#%s#%d", tenantID, strings.ToLower(domain), stableShard(alias, 16))
	pk := fmt.Sprintf("%s#%s", tenantID, alias)

	put := types.TransactWriteItem{Put: &types.Put{
		TableName:           aws.String(tableName),
		ConditionExpression: aws.String("attribute_not_exists(pk)"),
		Item: map[string]types.AttributeValue{
			"pk":          &types.AttributeValueMemberS{Value: pk},
			"tenantId":    &types.AttributeValueMemberS{Value: tenantID},
			"alias":       &types.AttributeValueMemberS{Value: alias},
			"domain":      &types.AttributeValueMemberS{Value: domain},
			"domainShard": &types.AttributeValueMemberS{Value: domainShard},
			"longUrl":     &types.AttributeValueMemberS{Value: cr.LongURL},
			"createdAt":   &types.AttributeValueMemberS{Value: now},
		},
	}}

	// Optional TTL
	if cr.TTLSeconds > 0 {
		put.Put.Item["ttl"] = &types.AttributeValueMemberN{Value: fmt.Sprintf("%d", time.Now().UTC().Unix()+cr.TTLSeconds)}
	}

	_, err := db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: []types.TransactWriteItem{put}})
	if err != nil {
		var ccfe *types.TransactionCanceledException
		if errors.As(err, &ccfe) || strings.Contains(strings.ToLower(err.Error()), "conditional") {
			return resp(409, map[string]string{"error": "alias already in use"}), nil
		}
		return resp(500, map[string]string{"error": "internal error"}), nil
	}

	short := fmt.Sprintf("https://%s/%s", domain, alias)
	out := CreateResponse{Alias: alias, ShortURL: short, LongURL: cr.LongURL}
	if cr.TTLSeconds > 0 {
		out.ExpiresAt = time.Unix(time.Now().UTC().Unix()+cr.TTLSeconds, 0).UTC().Format(time.RFC3339)
	}
	return resp(201, out), nil
}

func resp(code int, body any) events.APIGatewayV2HTTPResponse {
	b, _ := json.Marshal(body)
	return events.APIGatewayV2HTTPResponse{StatusCode: code, Body: string(b), Headers: map[string]string{"Content-Type": "application/json"}}
}

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func randomAlias(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	for i := 0; i < n; i++ {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func isValidAlias(s string) bool {
	if len(s) < 3 || len(s) > 64 { return false }
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' { continue }
		return false
	}
	return true
}

func stableShard(s string, mod int) int {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ { h ^= uint32(s[i]); h *= 16777619 }
	return int(h % uint32(mod))
}

func main() { lambda.Start(handler) }
