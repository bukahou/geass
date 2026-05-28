package tag

import "context"

// Service 是 tag 字典的业务层接口。
//
// 跟其他资源 service 的差异:
//   - 无 URL enrich (不需要 urlBuilder)
//   - 无分页 (全量返回, 数据量小)
//   - 无业务逻辑 (3 个方法都是透传 repo)
//
// 仍保留 service 层的原因: 跟 5 资源结构一致, 预留未来扩展位
// (如 tag 数量大时加缓存, 或加 tag 使用统计字段时业务处理)。
type Service interface {
	ListAll(ctx context.Context) ([]*Tag, error)
	ListByType(ctx context.Context, tagType string) ([]*Tag, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*Tag, error)
}

type service struct {
	repo Repository
}

// NewService 工厂构造, 依赖注入 repo, 由 register.go 装配。
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) ListAll(ctx context.Context) ([]*Tag, error) {
	return s.repo.ListAll(ctx)
}

func (s *service) ListByType(ctx context.Context, tagType string) ([]*Tag, error) {
	return s.repo.ListByType(ctx, tagType)
}

func (s *service) ListByIDs(ctx context.Context, ids []int64) ([]*Tag, error) {
	return s.repo.ListByIDs(ctx, ids)
}
