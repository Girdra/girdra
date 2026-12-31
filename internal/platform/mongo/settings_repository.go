package mongo

import (
	"context"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type SettingsRepository struct {
	collection *mongo.Collection
	cipher     *settingsCipher
}

func NewSettingsRepository(db *Database) *SettingsRepository {
	return &SettingsRepository{collection: db.DB.Collection("settings"), cipher: db.settingsCipher}
}

func (r *SettingsRepository) Get(
	ctx context.Context,
) (settings.RuntimeSettings, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var dto settingsDTO
	if err := r.collection.FindOne(ctx, bson.M{"$or": bson.A{bson.M{"type": settings.TypeRuntime}, bson.M{"document_id": settings.DocumentID}}}).
		Decode(&dto); err != nil {
		return settings.RuntimeSettings{}, mapError(err)
	}

	dto, err := r.cipher.open(dto)
	if err != nil {
		return settings.RuntimeSettings{}, err
	}

	return fromSettingsDTO(dto), nil
}

func (r *SettingsRepository) Save(
	ctx context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	previousVersion := value.Version

	dto, sealErr := r.cipher.seal(toSettingsDTO(value))
	if sealErr != nil {
		return settings.RuntimeSettings{}, sealErr
	}

	if previousVersion == 0 {
		value.Version = 1
		dto.Version = 1
		_, err := r.collection.ReplaceOne(
			ctx,
			bson.M{
				"$or": bson.A{
					bson.M{"type": settings.TypeRuntime},
					bson.M{"document_id": settings.DocumentID},
				},
			},
			dto,
			options.Replace().SetUpsert(true),
		)

		return value, mapError(err)
	}

	value.Version++
	dto.Version = value.Version

	result, err := r.collection.ReplaceOne(
		ctx,
		bson.M{
			"$or": bson.A{
				bson.M{"type": settings.TypeRuntime},
				bson.M{"document_id": settings.DocumentID},
			},
			"version": previousVersion,
		},
		dto,
	)
	if err != nil {
		return settings.RuntimeSettings{}, mapError(err)
	}

	if result.MatchedCount == 0 {
		return settings.RuntimeSettings{}, domain.ErrConflict
	}

	return value, nil
}

func toSettingsDTO(value settings.RuntimeSettings) settingsDTO {
	return settingsDTO{
		Type:               settings.TypeRuntime,
		DocumentID:         settings.DocumentID,
		OIDCIssuer:         value.OIDCIssuer,
		GoogleClientID:     value.GoogleClientID,
		GoogleClientSecret: value.GoogleClientSecret,
		GoogleRedirectURL:  value.GoogleRedirectURL,
		AllowedGoogleEmail: value.AllowedGoogleEmail,
		SessionSecret:      value.SessionSecret,
		AppDomain:          value.AppDomain,
		AuthDisabled:       value.AuthDisabled,
		MCPEnabled:         value.MCPEnabled,
		MCPPublicBaseURL:   value.MCPPublicBaseURL,
		MCPAllowedOrigins: append(
			[]string(nil),
			value.MCPAllowedOrigins...),
		MCPAccessTokenTTLSeconds:         value.MCPAccessTokenTTLSeconds,
		MCPCodeTTLSeconds:                value.MCPCodeTTLSeconds,
		MCPRefreshTokenTTLSeconds:        value.MCPRefreshTokenTTLSeconds,
		MCPSessionTimeoutSeconds:         value.MCPSessionTimeoutSeconds,
		ObjectStorageEnabled:             value.ObjectStorageEnabled,
		ObjectStorageEndpoint:            value.ObjectStorageEndpoint,
		ObjectStorageRegion:              value.ObjectStorageRegion,
		ObjectStorageBucket:              value.ObjectStorageBucket,
		ObjectStoragePrefix:              value.ObjectStoragePrefix,
		ObjectStorageAccessKeyID:         value.ObjectStorageAccessKeyID,
		ObjectStorageSecretKey:           value.ObjectStorageSecretKey,
		ObjectStorageUsePathStyle:        value.ObjectStorageUsePathStyle,
		ConnectorEncryptionSecret:        value.ConnectorEncryptionSecret,
		ConnectorEncryptionSecretVersion: value.ConnectorEncryptionSecretVersion,
		ConnectorEncryptionKeys:          cloneStringMap(value.ConnectorEncryptionKeys),
		WebPushEnabled:                   value.WebPushEnabled,
		WebPushSubject:                   value.WebPushSubject,
		WebPushPublicKey:                 value.WebPushPublicKey,
		WebPushPrivateKey:                value.WebPushPrivateKey,
		MigrationAlertsEnabled:           value.MigrationAlertsEnabled,
		SMTPHost:                         value.SMTPHost,
		SMTPPort:                         value.SMTPPort,
		SMTPUseTLS:                       value.SMTPUseTLS,
		SMTPUseStartTLS:                  value.SMTPUseStartTLS,
		SMTPUsername:                     value.SMTPUsername,
		SMTPPassword:                     value.SMTPPassword,
		SMTPFrom:                         value.SMTPFrom,
		MigrationAlertRecipients: append(
			[]string(nil),
			value.MigrationAlertRecipients...),
		Version:   value.Version,
		UpdatedAt: value.UpdatedAt.UTC(),
	}
}

func fromSettingsDTO(value settingsDTO) settings.RuntimeSettings {
	return settings.RuntimeSettings{
		OIDCIssuer:         value.OIDCIssuer,
		GoogleClientID:     value.GoogleClientID,
		GoogleClientSecret: value.GoogleClientSecret,
		GoogleRedirectURL:  value.GoogleRedirectURL,
		AllowedGoogleEmail: value.AllowedGoogleEmail,
		SessionSecret:      value.SessionSecret,
		AppDomain:          value.AppDomain,
		AuthDisabled:       value.AuthDisabled,
		MCPEnabled:         value.MCPEnabled,
		MCPPublicBaseURL:   value.MCPPublicBaseURL,
		MCPAllowedOrigins: append(
			[]string(nil),
			value.MCPAllowedOrigins...),
		MCPAccessTokenTTLSeconds:         value.MCPAccessTokenTTLSeconds,
		MCPCodeTTLSeconds:                value.MCPCodeTTLSeconds,
		MCPRefreshTokenTTLSeconds:        value.MCPRefreshTokenTTLSeconds,
		MCPSessionTimeoutSeconds:         value.MCPSessionTimeoutSeconds,
		ObjectStorageEnabled:             value.ObjectStorageEnabled,
		ObjectStorageEndpoint:            value.ObjectStorageEndpoint,
		ObjectStorageRegion:              value.ObjectStorageRegion,
		ObjectStorageBucket:              value.ObjectStorageBucket,
		ObjectStoragePrefix:              value.ObjectStoragePrefix,
		ObjectStorageAccessKeyID:         value.ObjectStorageAccessKeyID,
		ObjectStorageSecretKey:           value.ObjectStorageSecretKey,
		ObjectStorageUsePathStyle:        value.ObjectStorageUsePathStyle,
		ConnectorEncryptionSecret:        value.ConnectorEncryptionSecret,
		ConnectorEncryptionSecretVersion: value.ConnectorEncryptionSecretVersion,
		ConnectorEncryptionKeys:          cloneStringMap(value.ConnectorEncryptionKeys),
		WebPushEnabled:                   value.WebPushEnabled,
		WebPushSubject:                   value.WebPushSubject,
		WebPushPublicKey:                 value.WebPushPublicKey,
		WebPushPrivateKey:                value.WebPushPrivateKey,
		MigrationAlertsEnabled:           value.MigrationAlertsEnabled,
		SMTPHost:                         value.SMTPHost,
		SMTPPort:                         value.SMTPPort,
		SMTPUseTLS:                       value.SMTPUseTLS,
		SMTPUseStartTLS:                  value.SMTPUseStartTLS,
		SMTPUsername:                     value.SMTPUsername,
		SMTPPassword:                     value.SMTPPassword,
		SMTPFrom:                         value.SMTPFrom,
		MigrationAlertRecipients: append(
			[]string(nil),
			value.MigrationAlertRecipients...),
		Version:   value.Version,
		UpdatedAt: value.UpdatedAt.UTC(),
	}
}
