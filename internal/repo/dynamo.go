package repo

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"health-dashboard/internal/model"
)

type Dynamo struct {
	table string
	db    *dynamodb.Client
}

type row struct {
	PK     string `dynamodbav:"pk"`
	SK     string `dynamodbav:"sk"`
	GSI1PK string `dynamodbav:"gsi1pk,omitempty"`
	GSI1SK string `dynamodbav:"gsi1sk,omitempty"`
	Gen    int    `dynamodbav:"gen,omitempty"`
	Doc    string `dynamodbav:"doc"`
}

func NewDynamo(ctx context.Context, table string) (*Dynamo, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &Dynamo{table: table, db: dynamodb.NewFromConfig(cfg)}, nil
}

func (d *Dynamo) put(ctx context.Context, item row) error {
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return err
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: &d.table,
		Item:      av,
	})
	return err
}

// putVersion writes item only when it is new or its gen still matches prev.
func (d *Dynamo) putVersion(ctx context.Context, item row, prev int) error {
	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return err
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           &d.table,
		Item:                av,
		ConditionExpression: aws.String("attribute_not_exists(pk) OR attribute_not_exists(#g) OR #g = :prev"),
		ExpressionAttributeNames: map[string]string{
			"#g": "gen",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":prev": &types.AttributeValueMemberN{Value: strconv.Itoa(prev)},
		},
	})
	if err != nil {
		var failed *types.ConditionalCheckFailedException
		if errors.As(err, &failed) {
			return ErrConflict
		}
	}
	return err
}

func (d *Dynamo) get(ctx context.Context, pk, sk string) (row, error) {
	out, err := d.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &d.table,
		Key: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: pk},
			"sk": &types.AttributeValueMemberS{Value: sk},
		},
	})
	if err != nil {
		return row{}, err
	}
	if out.Item == nil {
		return row{}, ErrNotFound
	}
	var item row
	if err := attributevalue.UnmarshalMap(out.Item, &item); err != nil {
		return row{}, err
	}
	return item, nil
}

func (d *Dynamo) LoadProgramme(ctx context.Context) (model.Programme, error) {
	item, err := d.get(ctx, "PROGRAMME", "CURRENT")
	if err != nil {
		return model.Programme{}, err
	}
	var p model.Programme
	if err := json.Unmarshal([]byte(item.Doc), &p); err != nil {
		return model.Programme{}, err
	}
	p.Generation = item.Gen
	return p, nil
}

func (d *Dynamo) SaveProgramme(ctx context.Context, p model.Programme) error {
	prev := p.Generation
	p.Generation = prev + 1
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return d.putVersion(ctx, row{PK: "PROGRAMME", SK: "CURRENT", Gen: p.Generation, Doc: string(b)}, prev)
}

func (d *Dynamo) LoadSession(ctx context.Context, id string) (model.Session, error) {
	item, err := d.get(ctx, "SESSION", id)
	if err != nil {
		return model.Session{}, err
	}
	var s model.Session
	if err := json.Unmarshal([]byte(item.Doc), &s); err != nil {
		return model.Session{}, err
	}
	s.Generation = item.Gen
	return s, nil
}

func (d *Dynamo) SaveSession(ctx context.Context, s model.Session) error {
	prev := s.Generation
	s.Generation = prev + 1
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return d.putVersion(ctx, row{
		PK:     "SESSION",
		SK:     s.ID,
		GSI1PK: "SESSION",
		GSI1SK: s.Date + "#" + s.ID,
		Gen:    s.Generation,
		Doc:    string(b),
	}, prev)
}

func (d *Dynamo) DeleteSession(ctx context.Context, id string) error {
	if err := d.DeleteHeart(ctx, id); err != nil {
		return err
	}
	return d.remove(ctx, "SESSION", id)
}

func (d *Dynamo) remove(ctx context.Context, pk, sk string) error {
	_, err := d.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: &d.table,
		Key: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: pk},
			"sk": &types.AttributeValueMemberS{Value: sk},
		},
	})
	return err
}

func (d *Dynamo) LoadHeart(ctx context.Context, sessionID string) (model.HeartLog, error) {
	item, err := d.get(ctx, "HEART", sessionID)
	if err != nil {
		return model.HeartLog{}, err
	}
	var log model.HeartLog
	if err := json.Unmarshal([]byte(item.Doc), &log); err != nil {
		return model.HeartLog{}, err
	}
	log.Generation = item.Gen
	return log, nil
}

func (d *Dynamo) SaveHeart(ctx context.Context, log model.HeartLog) error {
	prev := log.Generation
	log.Generation = prev + 1
	b, err := json.Marshal(log)
	if err != nil {
		return err
	}
	return d.putVersion(ctx, row{PK: "HEART", SK: log.SessionID, Gen: log.Generation, Doc: string(b)}, prev)
}

func (d *Dynamo) ListSessions(ctx context.Context) ([]model.Session, error) {
	sessions := make([]model.Session, 0)
	var start map[string]types.AttributeValue
	for {
		out, err := d.db.Query(ctx, &dynamodb.QueryInput{
			TableName:              &d.table,
			IndexName:              aws.String("gsi1"),
			KeyConditionExpression: aws.String("gsi1pk = :pk"),
			ExpressionAttributeValues: map[string]types.AttributeValue{
				":pk": &types.AttributeValueMemberS{Value: "SESSION"},
			},
			ScanIndexForward:  aws.Bool(false),
			ExclusiveStartKey: start,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range out.Items {
			var r row
			if err := attributevalue.UnmarshalMap(item, &r); err != nil {
				return nil, err
			}
			var s model.Session
			if err := json.Unmarshal([]byte(r.Doc), &s); err != nil {
				return nil, err
			}
			s.Generation = r.Gen
			sessions = append(sessions, s)
		}
		if len(out.LastEvaluatedKey) == 0 {
			return sessions, nil
		}
		start = out.LastEvaluatedKey
	}
}

func (d *Dynamo) DeleteHeart(ctx context.Context, sessionID string) error {
	return d.remove(ctx, "HEART", sessionID)
}

func (d *Dynamo) LoadRuns(ctx context.Context) (model.RunLog, error) {
	item, err := d.get(ctx, "RUNS", "ALL")
	if err != nil {
		return model.RunLog{}, err
	}
	var log model.RunLog
	if err := json.Unmarshal([]byte(item.Doc), &log); err != nil {
		return model.RunLog{}, err
	}
	log.Generation = item.Gen
	return log, nil
}

func (d *Dynamo) SaveRuns(ctx context.Context, log model.RunLog) error {
	prev := log.Generation
	log.Generation = prev + 1
	b, err := json.Marshal(log)
	if err != nil {
		return err
	}
	return d.putVersion(ctx, row{PK: "RUNS", SK: "ALL", Gen: log.Generation, Doc: string(b)}, prev)
}

func (d *Dynamo) ActiveID(ctx context.Context) (string, error) {
	item, err := d.get(ctx, "ACTIVE", "CURRENT")
	if err == ErrNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var body struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal([]byte(item.Doc), &body); err != nil {
		return "", err
	}
	return body.SessionID, nil
}

func (d *Dynamo) SetActive(ctx context.Context, id string) error {
	if id == "" {
		return d.remove(ctx, "ACTIVE", "CURRENT")
	}
	b, err := json.Marshal(map[string]string{"sessionId": id})
	if err != nil {
		return err
	}
	return d.put(ctx, row{PK: "ACTIVE", SK: "CURRENT", Doc: string(b)})
}
