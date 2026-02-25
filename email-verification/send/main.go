package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/smtp"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ses"
)

var (
	dynamoClient *dynamodb.Client
	sesClient    *ses.Client
	tableName    string
	senderEmail  string
)

type VerificationItem struct {
	Email     string `dynamodbav:"email"`
	Code      string `dynamodbav:"code"`
	ExpiresAt string `dynamodbav:"expires_at"` // ISO8601
}

func init() {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	dynamoClient = dynamodb.NewFromConfig(cfg)
	sesClient = ses.NewFromConfig(cfg)

	tableName = os.Getenv("DYNAMO_TABLE")
	senderEmail = os.Getenv("SENDER_EMAIL")
}

func generateCode(n int) (string, error) {
	const digits = "0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = digits[int(b[i])%len(digits)]
	}
	return string(b), nil
}

func sendEmail(recipient string, code string) error {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USER")
	smtpPass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SENDER_EMAIL")

	if smtpHost == "" || smtpPort == "" || smtpUser == "" || smtpPass == "" || from == "" {
		return fmt.Errorf("SMTP environment variables are not properly set")
	}

	subject := "Your Verification Code"
	body := fmt.Sprintf("Your verification code is: %s", code)

	message := []byte(
		"To: " + recipient + "\r\n" +
			"Subject: " + subject + "\r\n" +
			"MIME-version: 1.0;\r\n" +
			"Content-Type: text/plain; charset=\"UTF-8\";\r\n" +
			"\r\n" +
			body + "\r\n")

	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)
	err := smtp.SendMail(smtpHost+":"+smtpPort, auth, from, []string{recipient}, message)
	if err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}
	return nil
}

func storeCode(email, code string) error {
	item := VerificationItem{
		Email:     email,
		Code:      code,
		ExpiresAt: time.Now().Add(10 * time.Minute).Format(time.RFC3339),
	}

	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return err
	}

	_, err = dynamoClient.PutItem(context.TODO(), &dynamodb.PutItemInput{
		TableName: aws.String(tableName),
		Item:      av,
	})
	return err
}

func handler(ctx context.Context, event map[string]interface{}) (events.APIGatewayProxyResponse, error) {
	bodyStr, ok := event["body"].(string)
	if !ok || bodyStr == "" {
		return events.APIGatewayProxyResponse{
			StatusCode: 400,
			Body:       "Invalid request body",
		}, nil
	}

	var payload struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal([]byte(bodyStr), &payload); err != nil || payload.Email == "" {
		return events.APIGatewayProxyResponse{
			StatusCode: 400,
			Body:       "Invalid input",
		}, nil
	}

	code, err := generateCode(6)
	if err != nil {
		log.Println("Code generation error:", err)
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       "Internal server error",
		}, nil
	}

	if err := storeCode(payload.Email, code); err != nil {
		log.Println("DynamoDB error:", err)
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       "Failed to store verification code",
		}, nil
	}

	if err := sendEmail(payload.Email, code); err != nil {
		log.Println("Email send error:", err)
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       "Failed to send verification email",
		}, nil
	}

	return events.APIGatewayProxyResponse{
		StatusCode: 200,
		Body:       "Verification code sent successfully",
	}, nil
}

func main() {
	lambda.Start(handler)
}
