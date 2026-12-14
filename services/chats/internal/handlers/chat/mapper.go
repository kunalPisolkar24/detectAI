package chat

import (
	"time"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
	chatv1 "github.com/kunalPisolkar24/detectAI/services/chats/proto/chats"
)

func chatToProto(chat chatmodels.Chat) *chatv1.Chat {
	return &chatv1.Chat{
		Id:        chat.ID,
		Title:     chat.Title,
		CreatedAt: timestamppb.New(chat.CreatedAt),
		UpdatedAt: timestamppb.New(chat.UpdatedAt),
	}
}

func summaryToProto(summary chatmodels.ChatSummary) *chatv1.ChatSummary {
	return &chatv1.ChatSummary{
		Id:        summary.ID,
		Title:     summary.Title,
		UpdatedAt: timestamppb.New(summary.UpdatedAt),
	}
}

func messageToProto(message chatmodels.Message) (*chatv1.Message, error) {
	analysis, err := analysisToProto(message.Analysis)
	if err != nil {
		return nil, err
	}
	return &chatv1.Message{
		Id:        message.ID,
		ChatId:    message.ChatID,
		Role:      roleToProto(message.Role),
		Content:   message.Content,
		Analysis:  analysis,
		CreatedAt: timestamppb.New(message.CreatedAt),
	}, nil
}

func analysisToProto(analysis *chatmodels.Analysis) (*chatv1.Analysis, error) {
	if analysis == nil {
		return nil, nil
	}
	result, err := resultToProto(analysis.Result)
	if err != nil {
		return nil, err
	}
	return &chatv1.Analysis{
		State:           stateToProto(analysis.State),
		Model:           modelToProto(analysis.Model),
		SourceMessageId: analysis.SourceMessageID,
		Error:           analysis.Error,
		Result:          result,
	}, nil
}

func resultToProto(result *chatmodels.AnalysisResult) (*chatv1.AnalysisResult, error) {
	if result == nil {
		return nil, nil
	}
	proto := &chatv1.AnalysisResult{
		Label:      labelToProto(result.Label),
		Confidence: result.Confidence,
		Scores:     &chatv1.Scores{Ai: result.Scores.AI, Human: result.Scores.Human},
	}
	for _, highlight := range result.Highlights {
		proto.Highlights = append(proto.Highlights, &chatv1.Highlight{
			CharStart:    highlight.CharStart,
			CharEnd:      highlight.CharEnd,
			AiConfidence: highlight.AIConfidence,
			Label:        labelToProto(highlight.Label),
		})
	}
	if result.Raw != nil {
		raw, err := structpb.NewStruct(result.Raw)
		if err != nil {
			return nil, err
		}
		proto.Raw = raw
	}
	return proto, nil
}

func analysisFromProto(state chatv1.AnalysisState, model chatv1.Model, sourceMessageID, analysisError string, result *chatv1.AnalysisResult) (*chatmodels.Analysis, error) {
	analysis := &chatmodels.Analysis{
		State:           stateFromProto(state),
		Model:           modelFromProto(model),
		SourceMessageID: sourceMessageID,
		Error:           analysisError,
	}
	if result != nil {
		analysis.Result = resultFromProto(result)
	}
	return analysis, nil
}

func resultFromProto(result *chatv1.AnalysisResult) *chatmodels.AnalysisResult {
	converted := &chatmodels.AnalysisResult{
		Label:      labelFromProto(result.Label),
		Confidence: result.Confidence,
	}
	if result.Scores != nil {
		converted.Scores = chatmodels.Scores{AI: result.Scores.Ai, Human: result.Scores.Human}
	}
	for _, highlight := range result.Highlights {
		converted.Highlights = append(converted.Highlights, chatmodels.Highlight{
			CharStart:    highlight.CharStart,
			CharEnd:      highlight.CharEnd,
			AIConfidence: highlight.AiConfidence,
			Label:        labelFromProto(highlight.Label),
		})
	}
	if result.Raw != nil {
		converted.Raw = result.Raw.AsMap()
	}
	return converted
}

func roleToProto(role chatmodels.Role) chatv1.Role {
	switch role {
	case chatmodels.RoleUser:
		return chatv1.Role_ROLE_USER
	case chatmodels.RoleAssistant:
		return chatv1.Role_ROLE_ASSISTANT
	default:
		return chatv1.Role_ROLE_UNSPECIFIED
	}
}

func stateToProto(state chatmodels.AnalysisState) chatv1.AnalysisState {
	switch state {
	case chatmodels.StateRunning:
		return chatv1.AnalysisState_ANALYSIS_STATE_RUNNING
	case chatmodels.StateCompleted:
		return chatv1.AnalysisState_ANALYSIS_STATE_COMPLETED
	case chatmodels.StateFailed:
		return chatv1.AnalysisState_ANALYSIS_STATE_FAILED
	case chatmodels.StateCancelled:
		return chatv1.AnalysisState_ANALYSIS_STATE_CANCELLED
	default:
		return chatv1.AnalysisState_ANALYSIS_STATE_UNSPECIFIED
	}
}

func modelToProto(model chatmodels.Model) chatv1.Model {
	switch model {
	case chatmodels.ModelSpark:
		return chatv1.Model_MODEL_SPARK
	case chatmodels.ModelFlare:
		return chatv1.Model_MODEL_FLARE
	default:
		return chatv1.Model_MODEL_UNSPECIFIED
	}
}

func labelToProto(label chatmodels.Label) chatv1.Label {
	switch label {
	case chatmodels.LabelAI:
		return chatv1.Label_LABEL_AI
	case chatmodels.LabelHuman:
		return chatv1.Label_LABEL_HUMAN
	default:
		return chatv1.Label_LABEL_UNSPECIFIED
	}
}

// An unspecified state stays empty and the domain validator rejects it.
func stateFromProto(state chatv1.AnalysisState) chatmodels.AnalysisState {
	switch state {
	case chatv1.AnalysisState_ANALYSIS_STATE_RUNNING:
		return chatmodels.StateRunning
	case chatv1.AnalysisState_ANALYSIS_STATE_COMPLETED:
		return chatmodels.StateCompleted
	case chatv1.AnalysisState_ANALYSIS_STATE_FAILED:
		return chatmodels.StateFailed
	case chatv1.AnalysisState_ANALYSIS_STATE_CANCELLED:
		return chatmodels.StateCancelled
	default:
		return ""
	}
}

func modelFromProto(model chatv1.Model) chatmodels.Model {
	switch model {
	case chatv1.Model_MODEL_SPARK:
		return chatmodels.ModelSpark
	case chatv1.Model_MODEL_FLARE:
		return chatmodels.ModelFlare
	default:
		return ""
	}
}

func labelFromProto(label chatv1.Label) chatmodels.Label {
	switch label {
	case chatv1.Label_LABEL_AI:
		return chatmodels.LabelAI
	case chatv1.Label_LABEL_HUMAN:
		return chatmodels.LabelHuman
	default:
		return ""
	}
}

func timestampOf(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime()
}
