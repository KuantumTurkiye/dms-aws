package main

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"log"
	"os"
	"strconv"

	"gopkg.in/gomail.v2"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/signintech/gopdf"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

var srv *sheets.Service

type UserData struct {
	FirstName string
	LastName  string
	ID        int
}

var dynamoClient *dynamodb.Client
var (
	dynamoTable   string = ""
	spreadsheetId string = ""
	sheetId       int64  = 0
)

func init() {
	cfg, err := awsConfig.LoadDefaultConfig(context.TODO())
	if err != nil {
		log.Fatal("unable to load AWS SDK config:", err)
	}
	dynamoClient = dynamodb.NewFromConfig(cfg)
	dynamoTable = os.Getenv("DYNAMO_TABLE_MAX_ID")
	if dynamoTable == "" {
		log.Fatal("DYNAMO_TABLE_MAX_ID environment variable is not set")
	}

	spreadsheetId = os.Getenv("SPREADSHEET_ID")
	if spreadsheetId == "" {
		log.Fatal("SPREADSHEET_ID environment variable is not set")
	}
	sheetIdStr := os.Getenv("SHEET_ID")
	if sheetIdStr == "" {
		log.Fatal("SHEET_ID environment variable is not set")
	}
	if sheetId, err = strconv.ParseInt(sheetIdStr, 10, 64); err != nil {
		log.Fatalf("SHEET_ID environment variable is not a valid int64: %v", err)
	}

	ctx := context.Background()

	b, err := os.ReadFile("service-account.json")
	if err != nil {
		log.Fatalf("Service account JSON file could not be read: %v", err)
	}

	config, err := google.JWTConfigFromJSON(b, sheets.SpreadsheetsScope)
	if err != nil {
		log.Fatalf("Google Sheets authorization error: %v", err)
	}

	client := config.Client(ctx)

	srv, err = sheets.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		log.Fatalf("Sheets service could not be created: %v", err)
	}
}

func handler(ctx context.Context, _ events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	var mySheet *sheets.Sheet
	resp, err := srv.Spreadsheets.Get(spreadsheetId).Do()
	if err != nil {
		log.Printf("Sheet information could not be retrieved: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Sheet information could not be retrieved"}, nil
	}
	for _, sheet := range resp.Sheets {
		if sheet.Properties.SheetId == int64(sheetId) {
			fmt.Printf("Searching Sheet: %s (ID: %d)\n", sheet.Properties.Title, sheet.Properties.SheetId)
			mySheet = sheet
		} else {
			fmt.Printf("%s (ID: %d)\n", sheet.Properties.Title, sheet.Properties.SheetId)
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
	readRange := fmt.Sprintf("%s!A1:Z1000", mySheet.Properties.Title)
	respData, err := srv.Spreadsheets.Values.Get(spreadsheetId, readRange).Do()
	if err != nil {
		log.Printf("Table data could not be retrieved: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Table data could not be retrieved"}, nil
	}
	if len(respData.Values) == 0 {
		fmt.Println("Table data not found.")
		return events.APIGatewayProxyResponse{
			StatusCode: 404,
		}, nil
	}
	idIndex := -1
	header := respData.Values[0]
	for i, h := range header {
		if fmt.Sprintf("%v", h) == "ID" {
			idIndex = i
			break
		}
	}
	if idIndex == -1 {
		log.Printf("ID title not found.")
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "ID title not found"}, nil
	}

	var firstEmptyRowIndex = -1
	for i, row := range respData.Values {
		if len(row) <= idIndex || row[idIndex] == "" {
			firstEmptyRowIndex = i
			break
		}
	}

	if firstEmptyRowIndex == -1 {
		return events.APIGatewayProxyResponse{
			StatusCode: 404,
			Body:       "No empty ID found.",
		}, nil
	}

	maxID, err := generateNewID(dynamoTable, respData.Values, idIndex)

	if err != nil {
		log.Printf("New ID could not be generated: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "New ID could not be generated"}, nil
	}
	log.Printf("New ID: %d", maxID)

	rangePlvs := firstEmptyRowIndex + 1
	assignedID := strconv.Itoa(maxID)
	writeRange := fmt.Sprintf("'%s'!I%d", mySheet.Properties.Title, rangePlvs) // +2 çünkü A2'den başlıyoruz

	_, err = srv.Spreadsheets.Values.Update(spreadsheetId, writeRange, &sheets.ValueRange{
		Values: [][]interface{}{{assignedID}},
	}).ValueInputOption("RAW").Do()
	if err != nil {
		log.Printf("ID could not be written: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: err.Error()}, nil
	}

	row := respData.Values[firstEmptyRowIndex]
	firstName := fmt.Sprintf("%v", row[2])
	lastName := fmt.Sprintf("%v", row[3])
	email := fmt.Sprintf("%v", row[1])
	id := maxID

	pdfBytes, err := generatePDF(UserData{
		FirstName: firstName,
		LastName:  lastName,
		ID:        id,
	})
	if err != nil {
		log.Printf("PDF could not be generated: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "PDF could not be generated"}, nil
	}

	err = sendEmailWithPDF(email, firstName, lastName, pdfBytes)
	if err != nil {
		log.Printf("EMail could not be sent: %v", err)
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: "Email could not be sent"}, nil
	}

	msg := fmt.Sprintf("Assigned ID: %s (row: %d)", assignedID, rangePlvs)
	log.Println(msg)
	return events.APIGatewayProxyResponse{StatusCode: 200, Body: msg}, nil
}

func main() {
	lambda.Start(handler)
}

func generatePDF(user UserData) ([]byte, error) {
	const (
		width       = 1011.0
		height      = 639.0
		xCoord      = 70.0
		yCoord      = 260.0
		lineHeight  = 110.0
		fontSize    = 30.0
		idPadLength = 5
	)

	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: width, H: height}})
	pdf.AddPage()

	if err := pdf.Image("idcard.png", 0, 0, &gopdf.Rect{W: width, H: height}); err != nil {
		return nil, fmt.Errorf("background image error: %v", err)
	}

	if err := pdf.AddTTFFont("ArialNarrow", "ArialNarrow.ttf"); err != nil {
		return nil, fmt.Errorf("Font could not be added: %v", err)
	}
	if err := pdf.SetFont("ArialNarrow", "", fontSize); err != nil {
		return nil, fmt.Errorf("font could not be set: %v", err)
	}

	// Text color
	pdf.SetTextColor(11, 39, 69)

	// Name
	pdf.SetX(xCoord)
	pdf.SetY(yCoord)
	pdf.Cell(nil, user.FirstName)

	// Surname
	pdf.SetX(xCoord)
	pdf.SetY(yCoord + lineHeight)
	pdf.Cell(nil, user.LastName)

	// ID
	pdf.SetX(xCoord)
	pdf.SetY(yCoord + 2*lineHeight)
	pdf.Cell(nil, fmt.Sprintf("%0*d", idPadLength, user.ID))

	// PDF to []byte
	var buf bytes.Buffer
	if err := pdf.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func sendEmailWithPDF(toEmail, firstName, lastName string, pdfData []byte) error {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")
	smtpPortInt, err := strconv.Atoi(smtpPort)
	if err != nil {
		log.Println("SMTP_PORT environment variable is not a valid integer:", err)
		return err
	}
	smtpUser := os.Getenv("SMTP_USER")
	smtpPass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SENDER_EMAIL")

	if smtpHost == "" || smtpPort == "" || smtpUser == "" || smtpPass == "" || from == "" {
		return fmt.Errorf("SMTP environment variables are not properly set")
	}
	subject := "QTurkey Üyelik Kartınız"
	body := fmt.Sprintf("Merhaba %s %s,\n\nÜyelik kartınız ektedir.\n\nQTurkey ekibi", firstName, lastName)

	m := gomail.NewMessage()
	m.SetHeader("From", from)
	m.SetHeader("To", toEmail)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)
	m.Attach("membership_card.pdf", gomail.SetCopyFunc(func(w io.Writer) error {
		_, err := w.Write(pdfData)
		return err
	}))

	d := gomail.NewDialer(smtpHost, smtpPortInt, from, smtpPass)
	return d.DialAndSend(m)
}

func findMaxID(values [][]interface{}, idIndex int) int {
	maxID := 0
	for _, row := range values {
		if len(row) <= idIndex {
			continue
		}
		idStr := fmt.Sprintf("%v", row[idIndex])
		if idStr == "" {
			continue
		}
		id, err := strconv.Atoi(idStr)
		if err != nil {
			continue
		}
		if id > maxID {
			maxID = id
		}
	}
	return maxID
}
func generateNewID(tableName string, sheetValues [][]interface{}, idIndex int) (int, error) {
	ctx := context.TODO()

	// First attempt to atomically increment the LastMaxID in DynamoDB
	out, err := dynamoClient.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(tableName),
		Key: map[string]types.AttributeValue{
			"PK": &types.AttributeValueMemberS{Value: "LastMaxID"},
		},
		UpdateExpression: aws.String("SET LastMaxID = if_not_exists(LastMaxID, :zero) + :inc"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":zero": &types.AttributeValueMemberN{Value: "0"},
			":inc":  &types.AttributeValueMemberN{Value: "1"},
		},
		ReturnValues: types.ReturnValueUpdatedNew,
	})
	if err != nil {
		return 0, err
	}

	maxIDStr := out.Attributes["LastMaxID"].(*types.AttributeValueMemberN).Value
	maxID, _ := strconv.Atoi(maxIDStr)

	// If it's the first time (MaxID = 1), find the real maximum from the Sheet
	if maxID <= 1 {
		realMax := findMaxID(sheetValues, idIndex)
		if realMax > 0 {
			maxID = realMax + 1 // max + 1
			_, err := dynamoClient.UpdateItem(ctx, &dynamodb.UpdateItemInput{
				TableName: aws.String(tableName),
				Key: map[string]types.AttributeValue{
					"PK": &types.AttributeValueMemberS{Value: "LastMaxID"},
				},
				UpdateExpression: aws.String("SET LastMaxID = :new"),
				ExpressionAttributeValues: map[string]types.AttributeValue{
					":new": &types.AttributeValueMemberN{Value: strconv.Itoa(maxID)},
				},
			})
			if err != nil {
				return 0, err
			}
		}
	}

	return maxID, nil
}
