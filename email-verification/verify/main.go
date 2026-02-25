package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/golang-jwt/jwt/v5"
)

var dynamoClient *dynamodb.Client
var tableName string
var jwtSecret []byte

type VerificationInput struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type VerificationItem struct {
	Email     string `dynamodbav:"email"`
	Code      string `dynamodbav:"code"`
	ExpiresAt string `dynamodbav:"expires_at"`
}

func init() {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		log.Fatal("unable to load AWS SDK config:", err)
	}
	dynamoClient = dynamodb.NewFromConfig(cfg)
	tableName = os.Getenv("DYNAMO_TABLE")
	jwtSecret = []byte(os.Getenv("JWT_SECRET"))
}

func GenerateJWT(email string) (string, error) {
	claims := jwt.MapClaims{
		"email": email,
		"exp":   time.Now().Add(15 * time.Minute).Unix(),
		"iat":   time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

func handler(ctx context.Context, event map[string]interface{}) (events.APIGatewayProxyResponse, error) {
	bodyStr, ok := event["body"].(string)
	if !ok || bodyStr == "" {
		return events.APIGatewayProxyResponse{
			StatusCode: 400,
			Body:       "Invalid request body",
		}, nil
	}

	var input VerificationInput
	if err := json.Unmarshal([]byte(bodyStr), &input); err != nil || input.Email == "" || input.Code == "" {
		return events.APIGatewayProxyResponse{
			StatusCode: 400,
			Body:       "Invalid input",
		}, nil
	}

	out, err := dynamoClient.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &tableName,
		Key: map[string]types.AttributeValue{
			"email": &types.AttributeValueMemberS{Value: input.Email},
		},
	})
	if err != nil || out.Item == nil {
		return events.APIGatewayProxyResponse{
			StatusCode: 404,
			Body:       "Verification code not found",
		}, nil
	}

	var item VerificationItem
	if err := attributevalue.UnmarshalMap(out.Item, &item); err != nil {
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       "Internal server error, unable to unmarshal item",
		}, nil
	}

	if item.Code != input.Code {
		return events.APIGatewayProxyResponse{
			StatusCode: 401,
			Body:       "Invalid verification code",
		}, nil
	}

	expiry, err := time.Parse(time.RFC3339, item.ExpiresAt)
	if err != nil || time.Now().After(expiry) {
		return events.APIGatewayProxyResponse{
			StatusCode: 410,
			Body:       "Verification code expired",
		}, nil
	}

	jwtToken, err := GenerateJWT(input.Email)
	if err != nil {
		log.Println("JWT generation error:", err)
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       "Internal server error, unable to generate token",
		}, nil
	}

	response := map[string]string{
		"token": jwtToken,
	}
	responseJSON, err := json.Marshal(response)
	if err != nil {
		log.Println("JSON marshal error:", err)
		return events.APIGatewayProxyResponse{
			StatusCode:      500,
			Headers:         map[string]string{"Content-Type": "application/json"},
			IsBase64Encoded: false,
			Body:            `{"error": "Internal server error"}`,
		}, nil
	}

	return events.APIGatewayProxyResponse{
		StatusCode:      200,
		Headers:         map[string]string{"Content-Type": "application/json"},
		IsBase64Encoded: false,
		Body:            string(responseJSON),
	}, nil
}

func main() {
	lambda.Start(handler)
}
