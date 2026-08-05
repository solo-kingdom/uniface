package app

import (
	"errors"

	dagv1 "github.com/solo-kingdom/uniface/api/dag/v1"
	"github.com/solo-kingdom/uniface/pkg/dag/invocation"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Codec 定义应用 payload 与 protobuf Any 之间的转换边界。
type Codec[T any] interface {
	TypeURL() string
	Encode(T) (*anypb.Any, error)
	Decode(*dagv1.EntitySnapshot) (T, error)
}

// StringCodec 使用 google.protobuf.StringValue 编解码 string payload。
type StringCodec struct{}

const StringPayloadTypeURL = "type.googleapis.com/google.protobuf.StringValue"

func (StringCodec) TypeURL() string { return StringPayloadTypeURL }

func (StringCodec) Encode(value string) (*anypb.Any, error) {
	return anypb.New(wrapperspb.String(value))
}

func (StringCodec) Decode(snapshot *dagv1.EntitySnapshot) (string, error) {
	var value wrapperspb.StringValue
	if err := invocation.UnmarshalSnapshot(snapshot, &value); err != nil {
		return "", err
	}
	return value.GetValue(), nil
}

func zeroValue[T any]() (T, error) {
	var zero T
	return zero, errors.New("app: payload is unavailable")
}
