package chat

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	chatmodels "github.com/kunalPisolkar24/detectAI/services/chats/internal/models/chat"
)

func keysetFilter(chatID string, key chatmodels.CursorKey) bson.M {
	return bson.M{
		"chat_id": chatID,
		"$or": bson.A{
			bson.M{"created_at": bson.M{"$lt": key.T}},
			bson.M{"created_at": key.T, "_id": bson.M{"$lt": key.ID}},
		},
	}
}
