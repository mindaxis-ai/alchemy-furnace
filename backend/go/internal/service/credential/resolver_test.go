package credential

// resolver 测试(Task 11):provider 非敏感元数据填充链的行为锚点。

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/alchemy-furnace/server/internal/dao"
	"github.com/alchemy-furnace/server/model"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// newResolverTestDB 临时 sqlite 库并注入 dao 全局 DB,测试结束还原。
func newResolverTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "credential-resolver.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.LLMProvider{}, &model.LLMModel{}); err != nil {
		t.Fatalf("AutoMigrate llm models: %v", err)
	}
	previous := dao.DB
	dao.DB = db
	t.Cleanup(func() { dao.DB = previous })
}

func TestResolveCredentialsPopulatesProviderMetadata(t *testing.T) {
	newResolverTestDB(t)
	provider := &model.LLMProvider{
		Name: "deepseek", DisplayName: "DeepSeek 官方", Protocol: "deepseek",
		BaseURL: "https://api.deepseek.com", IsEnabled: true,
	}
	if err := dao.DB.Create(provider).Error; err != nil {
		t.Fatalf("create provider: %v", err)
	}
	mdl := &model.LLMModel{
		Name: "deepseek-chat", DisplayName: "DeepSeek Chat",
		ProviderID: provider.LLMProviderID, IsEnabled: true,
	}
	if err := dao.DB.Create(mdl).Error; err != nil {
		t.Fatalf("create model: %v", err)
	}

	got, err := NewResolver().ResolveCredentials(context.Background(), "deepseek-chat")
	if err != nil {
		t.Fatalf("ResolveCredentials: %v", err)
	}
	if got.Model != "deepseek-chat" {
		t.Fatalf("model = %q, want deepseek-chat", got.Model)
	}
	if got.ProviderName != "deepseek" {
		t.Fatalf("provider_name = %q, want deepseek (LLMProvider.Name)", got.ProviderName)
	}
	if got.ProviderType != "deepseek" {
		t.Fatalf("provider_type = %q, want deepseek (LLMProvider.Protocol)", got.ProviderType)
	}
	if got.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("base_url = %q, want provider base_url", got.BaseURL)
	}
}

func TestResolveCredentialsUnregisteredModelKeepsEmptyProvider(t *testing.T) {
	newResolverTestDB(t)

	got, err := NewResolver().ResolveCredentials(context.Background(), "never-registered")
	if err != nil {
		t.Fatalf("ResolveCredentials: %v", err)
	}
	if got.Model != "never-registered" {
		t.Fatalf("model = %q, want passthrough name", got.Model)
	}
	if got.ProviderName != "" || got.ProviderType != "" {
		t.Fatalf("unregistered model must keep empty provider metadata, got %+v", got)
	}
}

func TestEnabledOptionsAndImplicitCredentialsIgnoreLegacyFlags(t *testing.T) {
	newResolverTestDB(t)
	ctx := context.Background()
	available := &model.LLMProvider{Name: "available", BaseURL: "https://example.com", IsEnabled: true, SortOrder: 2}
	disabled := &model.LLMProvider{Name: "disabled", IsEnabled: true, SortOrder: 1}
	deleted := &model.LLMProvider{Name: "deleted", IsEnabled: true, SortOrder: 0}
	for _, provider := range []*model.LLMProvider{available, disabled, deleted} {
		if err := dao.DB.Create(provider).Error; err != nil {
			t.Fatal(err)
		}
	}
	first := &model.LLMModel{Name: "first", ProviderID: available.LLMProviderID, IsEnabled: true, SortOrder: 2}
	legacy := &model.LLMModel{Name: "legacy", ProviderID: available.LLMProviderID, IsEnabled: true, SortOrder: 3, IsDefault: true, IsSynthesis: true, IsFusion: true}
	off := &model.LLMModel{Name: "disabled-model", ProviderID: available.LLMProviderID, IsEnabled: false, SortOrder: 0}
	tombstone := &model.LLMModel{Name: "deleted-model", ProviderID: available.LLMProviderID, IsEnabled: true, SortOrder: 1}
	for _, entry := range []*model.LLMModel{
		first, legacy, tombstone,
		{Name: "first", ProviderID: disabled.LLMProviderID, IsEnabled: true, SortOrder: 0},
		{Name: "deleted-provider-model", ProviderID: deleted.LLMProviderID, IsEnabled: true},
	} {
		if err := dao.DB.Create(entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := dao.NewModelDao().SaveModel(ctx, off); err != nil {
		t.Fatal(err)
	}
	if err := dao.DB.Model(disabled).Update("is_enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if err := dao.DB.Delete(tombstone).Error; err != nil {
		t.Fatal(err)
	}
	if err := dao.DB.Delete(deleted).Error; err != nil {
		t.Fatal(err)
	}

	options, listErr := (&dao.ModelDao{}).FindEnabledOptions(ctx)
	if listErr != nil || len(options) != 2 || options[0].ID != first.LLMModelID || options[0].Name != first.Name || options[1].Name != legacy.Name {
		t.Errorf("enabled options = %+v, err = %v", options, listErr)
	}
	resolver := NewResolver()
	for name, resolve := range map[string]func(context.Context) (*ModelCredentials, error){
		"default":   resolver.ResolveDefaultCredentials,
		"synthesis": resolver.ResolveSynthesisCredentials,
		"fusion":    resolver.ResolveFusionCredentials,
	} {
		got, err := resolve(ctx)
		if err != nil || got.Model != first.Name {
			t.Errorf("%s credentials = %+v, err = %v", name, got, err)
		}
	}
	got, err := resolver.ResolveCredentials(ctx, first.Name)
	if err != nil || got.ProviderName != available.Name {
		t.Errorf("named credentials = %+v, err = %v", got, err)
	}
	got, err = resolver.ResolveModelByID(ctx, uuid.MustParse(legacy.LLMModelID))
	if err != nil || got.Model != legacy.Name {
		t.Errorf("selected credentials = %+v, err = %v", got, err)
	}
	for _, id := range []string{off.LLMModelID, tombstone.LLMModelID} {
		if _, err := resolver.ResolveModelByID(ctx, uuid.MustParse(id)); err == nil {
			t.Errorf("unavailable model %s should be rejected", id)
		}
	}
}
