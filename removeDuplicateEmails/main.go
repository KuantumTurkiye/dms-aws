package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
	"gopkg.in/gomail.v2"
)

var srv *sheets.Service
var (
	spreadsheetId string = ""
	sheetId       int64  = 0
)

func init() {
	ctx := context.Background()
	spreadsheetId = os.Getenv("SPREADSHEET_ID")
	if spreadsheetId == "" {
		log.Fatal("SPREADSHEET_ID environment variable is not set")
	}
	sheetIdStr := os.Getenv("SHEET_ID")
	if sheetIdStr == "" {
		log.Fatal("SHEET_ID environment variable is not set")
	}
	if sheetId_, err := strconv.ParseInt(sheetIdStr, 10, 64); err != nil {
		log.Fatalf("SHEET_ID environment variable is not a valid int64: %v", err)
		sheetId = sheetId_
	}

	b, err := os.ReadFile("service-account.json")
	if err != nil {
		log.Fatalf("Key file could not be read: %v", err)
	}

	config, err := google.JWTConfigFromJSON(b, sheets.SpreadsheetsScope)
	if err != nil {
		log.Fatalf("Authorization error: %v", err)
	}

	client := config.Client(ctx)
	srvi, err := sheets.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		log.Fatalf("Sheets service creation error: %v", err)
	} else {
		srv = srvi
		fmt.Println("Sheets service created successfully.")
	}
}

func handler(ctx context.Context, _ events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	var mySheet *sheets.Sheet
	resp, err := srv.Spreadsheets.Get(spreadsheetId).Do()
	if err != nil {
		log.Printf("Sheet not found: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Sheet not found"}, nil
	}
	for _, sheet := range resp.Sheets {
		fmt.Printf("Searching Sheet: %s (ID: %d)\n", sheet.Properties.Title, sheet.Properties.SheetId)
		if sheet.Properties.SheetId == int64(sheetId) {
			mySheet = sheet
			fmt.Printf("Matched Sheet: %s (ID: %d)\n", mySheet.Properties.Title, mySheet.Properties.SheetId)
			break
		}
	}
	if mySheet == nil {
		log.Printf("Sheet ID %d not found.", sheetId)
		return events.APIGatewayProxyResponse{
			StatusCode: 500,
			Body:       fmt.Sprintf("Sheet ID %d not found.", sheetId),
		}, nil
	} else {
		fmt.Printf("Found Sheet: %s (ID: %d)\n", mySheet.Properties.Title, mySheet.Properties.SheetId)
	}

	readRange := fmt.Sprintf("'%s'!A2:I", mySheet.Properties.Title)
	respData, err := srv.Spreadsheets.Values.Get(spreadsheetId, readRange).Do()
	if err != nil {
		log.Printf("Table data error: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Table data error"}, nil
	}

	rows := respData.Values
	seen := make(map[string]int)
	var deleteRequests []*sheets.Request
	var deleteIndices []int64
	for i := 0; i < len(rows); i++ {
		if len(rows[i]) < 2 {
			continue
		}
		email := strings.TrimSpace(fmt.Sprintf("%v", rows[i][1]))
		if email == "" {
			continue
		}
		if _, exists := seen[email]; exists {
			log.Printf("Duplicate email found: %s at row %d", email, i+1)
			deleteIndices = append(deleteIndices, int64(i+1))
			if err := sendDuplicateEmailNotification(email); err != nil {
				log.Printf("Failed to send notification for email %s: %v", email, err)
			} else {
				log.Printf("sending notification for email: %s", email)
			}
		} else {
			seen[email] = i
		}
	}
	for i := len(deleteIndices) - 1; i >= 0; i-- {
		deleteRequests = append(deleteRequests, &sheets.Request{
			DeleteDimension: &sheets.DeleteDimensionRequest{
				Range: &sheets.DimensionRange{
					SheetId:    sheetId,
					Dimension:  "ROWS",
					StartIndex: deleteIndices[i],
					EndIndex:   deleteIndices[i] + 1,
				},
			},
		})
	}
	if len(deleteRequests) == 0 {
		return events.APIGatewayProxyResponse{
			StatusCode: 200,
			Body:       "No duplicate emails found.",
		}, nil
	}

	_, err = srv.Spreadsheets.BatchUpdate(spreadsheetId, &sheets.BatchUpdateSpreadsheetRequest{
		Requests: deleteRequests,
	}).Do()
	if err != nil {
		log.Printf("Delete operation failed: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: err.Error()}, nil
	}

	body := fmt.Sprintf("%d duplicate email entries removed.", len(deleteRequests))
	log.Println(body)
	return events.APIGatewayProxyResponse{
		StatusCode: 200,
		Body:       body,
	}, nil
}

func main() {
	lambda.Start(handler)
}
func sendDuplicateEmailNotification(to string) error {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USER")
	smtpPass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SENDER_EMAIL")

	if smtpHost == "" || smtpPort == "" || smtpUser == "" || smtpPass == "" || from == "" {
		return fmt.Errorf("SMTP environment variables are not properly set")
	}

	port, err := strconv.Atoi(smtpPort)
	if err != nil {
		return fmt.Errorf("SMTP_PORT is not a valid integer: %v", err)
	}

	body := `Merhaba,

Bu e-posta adresi ile sistemimize birden fazla kayıt tespit edildiği için sadece bir tanesi tutulmuş, diğerleri sistemden kaldırılmıştır.

Eğer dijital kimlik kartınızı kaybettiyseniz veya tekrar talep etmek isterseniz, sistem üzerinden yeniden talep edebilirsiniz.

Teşekkür ederiz.
`

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", to)
	subject := "Kayıt Hakkında Bilgilendirme"
	encodedSubject := fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(subject)))
	m.SetHeader("Subject", encodedSubject)
	m.SetBody("text/plain", body)
	m.SetHeader("From", from)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	d := gomail.NewDialer(smtpHost, port, smtpUser, smtpPass)

	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("mail gönderilemedi: %v", err)
	}
	return nil
}
