// 模型调用凭证解析:供应商/模型凭证的两级解析链(model -> provider -> 解密 api_key)
// 对话服务、试炼服务共用;解析失败由调用方决定降级策略(试丹回退 nil,对话返回错误)
package credential

import (
	"context"
	"errors"
	"fmt"

	"github.com/alchemy-furnace/server/internal/configuration"
	"github.com/alchemy-furnace/server/internal/dao"
	apperrors "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Resolver 模型调用凭证解析接口
type Resolver interface {
	// ResolveCredentials 解析指定模型名的调用凭证(model -> provider -> 解密)
	// name 为空时解析默认模型;未登记模型回退仅含模型名的空凭证(Python 回退环境变量)
	ResolveCredentials(ctx context.Context, name string) (*ModelCredentials, error)

	// ResolveSynthesisCredentials 解析语言模式合成的可用模型凭证
	ResolveSynthesisCredentials(ctx context.Context) (*ModelCredentials, error)

	// ResolveFusionCredentials 解析未指定模型时的融合调用凭证
	ResolveFusionCredentials(ctx context.Context) (*ModelCredentials, error)
}

// ModelResolver credential.Resolver 实现:直接经 internal/dao 查询模型/供应商并解密 api_key
type ModelResolver struct{}

// NewResolver 构造凭证解析器
func NewResolver() *ModelResolver {
	return &ModelResolver{}
}

// ResolveCredentials 解析指定模型名的调用凭证
//   - 同名模型存在于多个供应商时,取 sort_order,llm_model_id 最小者并记录 warning(平局按业务键 uuid 文本)
//   - 找到已启用模型:返回供应商凭证(base_url + 解密 api_key)
//   - 找到但全部已停用:返回明确错误「该模型已停用，请更换模型」
//   - 未找到:返回仅含模型名的空凭证(Python 回退环境变量配置,向后兼容)并记录警告
//   - name 为空:解析默认模型
func (r *ModelResolver) ResolveCredentials(ctx context.Context, name string) (*ModelCredentials, error) {
	if name == "" {
		return r.ResolveDefaultCredentials(ctx)
	}

	var models []model.LLMModel
	if err := dao.GetDB().WithContext(ctx).Preload("Provider").Where("name = ?", name).
		Order("sort_order ASC, llm_model_id ASC").Find(&models).Error; err != nil {
		return nil, fmt.Errorf("查询模型配置失败: %w", err)
	}
	if len(models) == 0 {
		// 向后兼容:模型表无此记录时透传模型名,Python 回退环境变量凭证
		zap.L().Warn("[炼丹炉] 模型未在模型管理中登记，回退环境变量凭证", zap.String("model", name))
		return &ModelCredentials{Model: name}, nil
	}

	// 同名模型可能跨供应商存在多个:取第一个已启用者
	var selected *model.LLMModel
	enabledCount := 0
	for i := range models {
		if models[i].IsEnabled && models[i].Provider.IsEnabled {
			enabledCount++
			if selected == nil {
				selected = &models[i]
			}
		}
	}
	if selected == nil {
		for _, m := range models {
			if m.IsEnabled {
				return nil, errors.New("该模型所属供应商不可用，请更换模型")
			}
		}
		return nil, errors.New("该模型已停用，请更换模型")
	}
	if enabledCount > 1 {
		zap.L().Warn("[炼丹炉] 同名模型存在于多个供应商，按 sort_order,llm_model_id 取第一个",
			zap.String("model", name),
			zap.String("selected_id", selected.LLMModelID),
			zap.String("provider_id", selected.ProviderID))
	}

	return r.resolveModelCredentials(selected)
}

// ResolveDefaultCredentials selects an enabled model, with the existing environment fallback.
func (r *ModelResolver) ResolveDefaultCredentials(ctx context.Context) (*ModelCredentials, error) {
	m, err := dao.NewModelDao().TakeFirstEnabled(ctx)
	if err != nil {
		if err.IsType(apperrors.ErrorTypeRecordNotFound) {
			return &ModelCredentials{Model: configuration.Configuration.LLM.DefaultModel}, nil
		}
		return nil, err
	}
	return r.resolveModelCredentials(m)
}

func (r *ModelResolver) ResolveSynthesisCredentials(ctx context.Context) (*ModelCredentials, error) {
	return r.ResolveDefaultCredentials(ctx)
}

func (r *ModelResolver) ResolveFusionCredentials(ctx context.Context) (*ModelCredentials, error) {
	m, err := dao.NewModelDao().TakeFirstEnabled(ctx)
	if err != nil {
		if err.IsType(apperrors.ErrorTypeRecordNotFound) {
			return nil, errors.New("暂无可用融合模型，请前往「设置 → 模型管理」启用模型")
		}
		return nil, err
	}
	return r.resolveModelCredentials(m)
}

// ResolveModelByID resolves exactly the configured model chosen for an operation.
func (r *ModelResolver) ResolveModelByID(ctx context.Context, id uuid.UUID) (*ModelCredentials, error) {
	m, err := dao.NewModelDao().TakeModelByUUID(ctx, id)
	if err != nil {
		if err.IsType(apperrors.ErrorTypeRecordNotFound) {
			return nil, errors.New("所选模型已删除，请更换模型")
		}
		return nil, err
	}
	if !m.IsEnabled {
		return nil, errors.New("所选模型已停用，请更换模型")
	}
	return r.resolveModelCredentials(m)
}

func (r *ModelResolver) resolveModelCredentials(m *model.LLMModel) (*ModelCredentials, error) {
	p := m.Provider
	if !p.IsEnabled {
		return nil, errors.New("该模型所属供应商不可用，请更换模型")
	}

	apiKey, err := DecryptAPIKey(p.APIKeyEncrypted)
	if err != nil {
		return nil, err
	}
	return &ModelCredentials{
		Model:        m.Name,
		BaseURL:      p.BaseURL,
		APIKey:       apiKey,
		ProviderName: p.Name,
		ProviderType: p.Protocol,
	}, nil
}
