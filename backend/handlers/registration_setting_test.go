package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

func TestIsRegistrationEnabled(t *testing.T) {
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	assert.True(t, IsRegistrationEnabled(), "no row: default enabled")

	require.NoError(t, db.Create(&models.SystemSetting{Key: settingRegistrationEnabled, Value: "false"}).Error)
	assert.False(t, IsRegistrationEnabled())

	require.NoError(t, db.Model(&models.SystemSetting{}).Where(map[string]interface{}{"key": settingRegistrationEnabled}).Update("value", "true").Error)
	assert.True(t, IsRegistrationEnabled())

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	assert.False(t, IsRegistrationEnabled(), "database error fails closed")
}
