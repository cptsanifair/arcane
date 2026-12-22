package provider

import (
	"time"

	"getarcane.dev/arcane/v3/internal/database"
	environmentInternal "getarcane.dev/arcane/v3/internal/environment"
)

type (
	Provider struct {
		database.BaseModel

		LastFetchedAt        *time.Time                        `gorm:"column:last_fetched_at"`
		Name                 string                            `gorm:"column:name" sortable:"true"`
		Kind                 string                            `gorm:"column:kind"`
		PresetID             string                            `gorm:"column:preset_id"`
		Definition           string                            `gorm:"column:definition"`
		Inputs               map[string]string                 `gorm:"column:inputs;not null;default:'{}';serializer:json"`
		Credentials          string                            `gorm:"column:credentials"`
		Path                 string                            `gorm:"column:path"`
		KeyPrefix            string                            `gorm:"column:key_prefix"`
		RefreshInterval      string                            `gorm:"column:refresh_interval"`
		LastError            string                            `gorm:"column:last_error"`
		Environments         []environmentInternal.Environment `gorm:"many2many:provider_environments;joinForeignKey:ProviderID;joinReferences:EnvironmentID"`
		Projects             []ProviderProject                 `gorm:"foreignKey:ProviderID"`
		LastKeys             []string                          `gorm:"column:last_keys;not null;default:'[]';serializer:json"`
		LastKeyCount         int                               `gorm:"column:last_key_count"`
		LastSkippedKeyCount  int                               `gorm:"column:last_skipped_key_count"`
		AllEnvironments      bool                              `gorm:"column:all_environments"`
		InjectIntoContainers bool                              `gorm:"column:inject_into_containers"`
		Enabled              bool                              `gorm:"column:enabled"`
	}

	ProviderProject struct {
		ProviderID string `gorm:"column:provider_id;primaryKey"`
		Path       string `gorm:"column:path;primaryKey"`
	}
)

func (Provider) TableName() string { return "providers" }

func (ProviderProject) TableName() string { return "provider_projects" }
