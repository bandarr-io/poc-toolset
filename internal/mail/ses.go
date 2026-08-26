package mail

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// SES sends through Amazon SES using the standard AWS credential chain -- the
// same credentials Bedrock already uses, so enabling email adds no new secret
// to the deployment. Preferred over SMTP where an org disables app passwords.
type SES struct {
	cl   *sesv2.Client
	from string
	name string
}

func NewSES(ctx context.Context, from, fromName string) (*SES, error) {
	if from == "" {
		return nil, fmt.Errorf("SES needs a verified From address")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return &SES{cl: sesv2.NewFromConfig(cfg), from: from, name: fromName}, nil
}

func (s *SES) Enabled() bool { return true }

func (s *SES) Send(ctx context.Context, m Message) error {
	if m.To == "" {
		return fmt.Errorf("no recipient")
	}
	from := s.from
	if s.name != "" {
		from = fmt.Sprintf("%s <%s>", s.name, s.from)
	}
	_, err := s.cl.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(from),
		Destination:      &types.Destination{ToAddresses: []string{m.To}},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: aws.String(m.Subject), Charset: aws.String("UTF-8")},
				Body: &types.Body{
					Text: &types.Content{Data: aws.String(m.Body), Charset: aws.String("UTF-8")},
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("ses send: %w", err)
	}
	return nil
}
