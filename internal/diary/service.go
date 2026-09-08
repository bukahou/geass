package diary

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bukahou/geass/internal/mediaclient"
	"github.com/bukahou/geass/pkg/binuuid"
)

// 业务错误 —— api 层据此映射 Connect 错误码。
var (
	// ErrNotFound 找不到, 或者【不属于调用者】。
	//
	// ⚠️ 两种情况刻意用【同一个】错误: 若"别人的日记"返回 403 而"不存在"返回 404,
	// 攻击者就能靠状态码枚举出哪些 id 是存在的 —— 而日记连"存在与否"都是隐私。
	ErrNotFound = errors.New("日记不存在")
	// ErrEmptyContent 正文为空。
	ErrEmptyContent = errors.New("日记正文不能为空")
	// ErrContentTooLong 正文超长。
	ErrContentTooLong = fmt.Errorf("日记正文超过 %d 字", MaxContentLen)
	// ErrBadMood 心情越界。
	ErrBadMood = fmt.Errorf("心情取值应在 %d-%d 之间", MoodMin, MoodMax)
	// ErrBadMediaType 关联作品类型非法。
	ErrBadMediaType = errors.New("关联作品的类型不在白名单")
	// ErrBadDate 日期格式非法。
	ErrBadDate = errors.New("日期格式应为 2006-01-02")
)

// jst 是"今天"的判定时区。
//
// ⚠️ 必须显式钉住: 容器里 TZ 是 UTC, 用本地日期会让日本时间上午 9 点之前
// 写的日记落到【昨天】—— 而那正是一天里最容易写日记的时段之一。
var jst = time.FixedZone("JST", 9*60*60)

// dateLayout 是 entry_date 的唯一格式。
const dateLayout = "2006-01-02"

// Entry 是 service 层对外的日记视图 (含 enrich 后的作品信息)。
type Entry struct {
	*Diary
	MediaInfo *mediaclient.MediaInfo
}

// Input 是创建/更新的入参。
//
// ⭐ 全量替换语义: Media 为 nil = 解除关联, Mood 为 0 = 取消心情。
// ⛔ 不做 PATCH 式的"不传就不改" —— 那要为每个字段加一个 has_ 标记,
// 而日记的编辑场景本来就是"整篇重存"。
type Input struct {
	EntryDate string // 空串 = 服务端的今天 (JST)
	Content   string
	Mood      int // 0 = 没标
	MediaType string
	MediaID   int64
}

// Service 是日记的业务层。
type Service interface {
	List(ctx context.Context, userID binuuid.ID, fromDate, toDate string, page, pageSize int) ([]*Entry, int64, error)
	Get(ctx context.Context, userID binuuid.ID, id int64) (*Entry, error)
	Create(ctx context.Context, userID binuuid.ID, in Input) (*Entry, error)
	Update(ctx context.Context, userID binuuid.ID, id int64, in Input) (*Entry, error)
	Delete(ctx context.Context, userID binuuid.ID, id int64) error
}

type service struct {
	repo  Repository
	media mediaclient.MediaClient
}

// NewDiaryService 构造日记业务层。
func NewDiaryService(repo Repository, media mediaclient.MediaClient) Service {
	return &service{repo: repo, media: media}
}

func (s *service) List(ctx context.Context, userID binuuid.ID, fromDate, toDate string, page, pageSize int) ([]*Entry, int64, error) {
	if fromDate != "" {
		if err := checkDate(fromDate); err != nil {
			return nil, 0, err
		}
	}
	if toDate != "" {
		if err := checkDate(toDate); err != nil {
			return nil, 0, err
		}
	}
	offset, limit := paging(page, pageSize)
	items, total, err := s.repo.ListByUser(ctx, userID, fromDate, toDate, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	return s.enrich(ctx, items), total, nil
}

func (s *service) Get(ctx context.Context, userID binuuid.ID, id int64) (*Entry, error) {
	d, err := s.repo.GetByIDAndUser(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrNotFound
	}
	got := s.enrich(ctx, []*Diary{d})
	return got[0], nil
}

func (s *service) Create(ctx context.Context, userID binuuid.ID, in Input) (*Entry, error) {
	if err := validate(&in); err != nil {
		return nil, err
	}
	d := &Diary{
		UserID:    userID,
		EntryDate: in.EntryDate,
		Content:   in.Content,
		Mood:      moodPtr(in.Mood),
	}
	if in.MediaType != "" {
		mt, id := in.MediaType, in.MediaID
		d.MediaType, d.MediaID = &mt, &id
	}
	if err := s.repo.Insert(ctx, d); err != nil {
		return nil, err
	}
	return s.enrich(ctx, []*Diary{d})[0], nil
}

func (s *service) Update(ctx context.Context, userID binuuid.ID, id int64, in Input) (*Entry, error) {
	if err := validate(&in); err != nil {
		return nil, err
	}
	// ⚠️ 全量替换: 未提供的可选字段显式写回 NULL, ⛔ 不是"保持原值"。
	fields := map[string]any{
		"content":    in.Content,
		"mood":       moodPtr(in.Mood),
		"media_type": nil,
		"media_id":   nil,
	}
	if in.MediaType != "" {
		fields["media_type"] = in.MediaType
		fields["media_id"] = in.MediaID
	}
	// ⚠️ entry_date 【不可改】—— 它是这条日记的归属日, 改了会让日历视图上
	// 一条已经存在的记录凭空换位置。要换日期就重写一条。
	n, err := s.repo.UpdateByIDAndUser(ctx, userID, id, fields)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.Get(ctx, userID, id)
}

func (s *service) Delete(ctx context.Context, userID binuuid.ID, id int64) error {
	n, err := s.repo.SoftDeleteByIDAndUser(ctx, userID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// enrich 批量补上关联作品的标题与封面。
//
// ⚠️ 调 media 失败时【整体降级】为不带 MediaInfo, ⛔ 不让日记读不出来 ——
// 日记的正文是用户自己写的, 它不该因为一个媒体服务不可用而看不见。
func (s *service) enrich(ctx context.Context, items []*Diary) []*Entry {
	out := make([]*Entry, 0, len(items))
	byType := map[string][]int64{}
	for _, d := range items {
		out = append(out, &Entry{Diary: d})
		if d.MediaType != nil && d.MediaID != nil {
			byType[*d.MediaType] = append(byType[*d.MediaType], *d.MediaID)
		}
	}
	if s.media == nil || len(byType) == 0 {
		return out
	}
	found := map[string]map[int64]*mediaclient.MediaInfo{}
	for mt, ids := range byType {
		info, err := s.media.BatchGetByType(ctx, mt, ids)
		if err != nil {
			continue // 单类型失败 → 这些条目不带作品信息, 其余照常
		}
		found[mt] = info
	}
	for _, e := range out {
		if e.MediaType == nil || e.MediaID == nil {
			continue
		}
		if m, ok := found[*e.MediaType]; ok {
			e.MediaInfo = m[*e.MediaID]
		}
	}
	return out
}

// ===== 校验 =====

func validate(in *Input) error {
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" {
		return ErrEmptyContent
	}
	// ⚠️ 按【字符数】而不是字节数: 中文一个字 3 字节,
	// 按字节算会让中文用户的上限只有三分之一。
	if len([]rune(in.Content)) > MaxContentLen {
		return ErrContentTooLong
	}
	if in.Mood != 0 && (in.Mood < MoodMin || in.Mood > MoodMax) {
		return ErrBadMood
	}
	if in.MediaType != "" && !IsValidMediaType(in.MediaType) {
		return ErrBadMediaType
	}
	if in.MediaType != "" && in.MediaID <= 0 {
		return ErrBadMediaType
	}
	// ⛔ 只给了 mediaId 没给类型 = 一个指不到任何东西的引用, 挡住。
	if in.MediaType == "" && in.MediaID > 0 {
		return ErrBadMediaType
	}
	if in.EntryDate == "" {
		in.EntryDate = time.Now().In(jst).Format(dateLayout)
		return nil
	}
	return checkDate(in.EntryDate)
}

func checkDate(s string) error {
	if _, err := time.Parse(dateLayout, s); err != nil {
		return ErrBadDate
	}
	return nil
}

func moodPtr(m int) *int8 {
	if m == 0 {
		return nil
	}
	v := int8(m)
	return &v
}

// paging 把 1-based 的 page/pageSize 换成 offset/limit, 并钉住边界。
func paging(page, pageSize int) (offset, limit int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return (page - 1) * pageSize, pageSize
}
