package api

import (
	"strconv"
	"time"

	"github.com/bukahou/geass-v3/pkg/binuuid"
	"github.com/bukahou/geass-v3/pkg/localauth"

	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/user/model"
)

// ============ User → Proto ============

// userToProto 把用户主体映射到对外视图。
//
// ⚠️ perms 单独传入而【不是】从 model.User 里读 —— model.User 是一行 DB 记录,
// 权限在另一张表。把它塞进 User 结构体会让"这个 User 的权限是不是已加载"
// 变成一个每个调用点都要想的问题, 而忘记加载的表现是【静默降权】。
// 作为参数就没有这个状态: 不传就编译不过。
//
// ⭐ perms 为 nil 时输出空数组而不是 null —— 空集是普通用户的正常状态。
func userToProto(u *model.User, perms []string) *userv1.User {
	if u == nil {
		return nil
	}
	if perms == nil {
		perms = []string{}
	}
	return &userv1.User{
		Id:            u.ID.String(),
		Username:      u.Username,
		Name:          u.DisplayName,
		Email:         u.EmailOrEmpty(),
		AvatarUrl:     u.AvatarURL,
		Status:        u.Status.String(),
		LastLoginAt:   timestampPtrOrNil(u.LastLoginAt),
		EmailVerified: u.EmailVerified,
		Permissions:   perms,
		CreatedAt:     timestampOrNil(u.CreatedAt),
		UpdatedAt:     timestampOrNil(u.UpdatedAt),
		// ⚠️ auth_type 列已不存在 —— 从「有没有口令哈希」推导。
		// 契约保留这个字段是因为管理台要据此决定显不显示密码相关操作,
		// 而那是个真实需求; 变的只是数据源 (一个事实一个来源)。
		AuthType:      authTypeOf(u),
		UpstreamEmail: u.UpstreamEmail,
	}
}

// authTypeOf 由 password_hash 是否为 NULL 推导账号类型。
func authTypeOf(u *model.User) string {
	if u.IsOIDCOnly() {
		return "federated"
	}
	return "password"
}

// usersToProto 批量映射。⚠️ permsOf 按用户 id 取权限, 缺失即空集。
func usersToProto(items []*model.User, permsOf map[string][]string) []*userv1.User {
	result := make([]*userv1.User, len(items))
	for i, u := range items {
		result[i] = userToProto(u, permsOf[u.ID.String()])
	}
	return result
}

// ============ Session → Proto ============

// sessionToProto 把守卫的会话记录映射成对外视图。
//
// ⚠️ currentID 来自 access token 的 sid claim ——
// ⛔ 不由前端猜, 也⛔不要求客户端上传 refresh 明文。
func sessionToProto(r localauth.SessionRecord, currentID string) *userv1.Session {
	id, _ := strconv.ParseInt(r.ID, 10, 64)
	return &userv1.Session{
		Id:           id,
		UserId:       r.UserID,
		DeviceInfo:   r.DeviceInfo,
		IpAddress:    r.ClientIP,
		ExpiresAt:    timestampOrNil(r.ExpiresAt),
		CreatedAt:    timestampOrNil(r.CreatedAt),
		LastActiveAt: timestampOrNil(r.LastActiveAt),
		IsValid:      true,
		// ⭐ 没有它, 用户点「登出其它设备」会连自己一起登出。
		IsCurrent: r.ID != "" && r.ID == currentID,
	}
}

func sessionsToProto(items []localauth.SessionRecord, currentID string) []*userv1.Session {
	result := make([]*userv1.Session, len(items))
	for i, r := range items {
		result[i] = sessionToProto(r, currentID)
	}
	return result
}

// ============ Setting ↔ Proto ============

func settingToProto(s *model.Setting) *userv1.Settings {
	if s == nil {
		return nil
	}
	return &userv1.Settings{
		UserId:               s.UserID.String(),
		Language:             s.Language,
		Theme:                s.Theme,
		Autoplay:             s.Autoplay,
		DefaultQuality:       s.DefaultQuality,
		VolumeLevel:          s.VolumeLevel,
		PlaybackSpeed:        s.PlaybackSpeed,
		ShowSubtitles:        s.ShowSubtitles,
		SubtitleLanguage:     s.SubtitleLanguage,
		NotificationsEnabled: s.NotificationsEnabled,
	}
}

func settingFromProto(p *userv1.Settings) *model.Setting {
	if p == nil {
		return nil
	}
	return &model.Setting{
		UserID:               mustParseUserID(p.GetUserId()),
		Language:             p.GetLanguage(),
		Theme:                p.GetTheme(),
		Autoplay:             p.GetAutoplay(),
		DefaultQuality:       p.GetDefaultQuality(),
		VolumeLevel:          p.GetVolumeLevel(),
		PlaybackSpeed:        p.GetPlaybackSpeed(),
		ShowSubtitles:        p.GetShowSubtitles(),
		SubtitleLanguage:     p.GetSubtitleLanguage(),
		NotificationsEnabled: p.GetNotificationsEnabled(),
	}
}

// ============ Stats → Proto ============

func statsToProto(s *model.Stats) *userv1.Stats {
	if s == nil {
		return nil
	}
	lastWatch := ""
	if s.LastWatchDate != nil && !s.LastWatchDate.IsZero() {
		lastWatch = s.LastWatchDate.Format("2006-01-02")
	}
	return &userv1.Stats{
		UserId:           s.UserID.String(),
		TotalWatchTime:   s.TotalWatchTime,
		TotalPlays:       s.TotalPlays,
		AnimeCount:       s.AnimeCount,
		AvCount:          s.AVCount,
		UraAnimeCount:    s.UraAnimeCount,
		ThreedCount:      s.ThreedCount,
		MusicCount:       s.MusicCount,
		FavoriteCount:    s.FavoriteCount,
		LastWatchDate:    lastWatch,
		MostWatchedGenre: s.MostWatchedGenre,
		StreakDays:       s.StreakDays,
		LongestStreak:    s.LongestStreak,
	}
}

// ============ LoginRecord → Proto ============

func loginRecordToProto(r *model.LoginRecord) *userv1.LoginRecord {
	if r == nil {
		return nil
	}
	return &userv1.LoginRecord{
		Id:            r.ID,
		UserId:        r.UserID.String(),
		LoginTime:     timestampOrNil(r.LoginTime),
		LogoutTime:    timestampPtrOrNil(r.LogoutTime),
		IpAddress:     r.IPAddress,
		DeviceInfo:    r.DeviceInfo,
		LoginStatus:   r.LoginStatus,
		FailureReason: r.FailureReason,
	}
}

func loginRecordsToProto(items []*model.LoginRecord) []*userv1.LoginRecord {
	result := make([]*userv1.LoginRecord, len(items))
	for i, r := range items {
		result[i] = loginRecordToProto(r)
	}
	return result
}

// ============ 工具 ============

func timestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// timestampPtrOrNil 处理 *time.Time (nullable DB 列)。
func timestampPtrOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}

// mustParseUserID 把 proto 的 UUID 字符串转回内部类型。
//
// ⚠️ 解析失败返回零值。这些映射的输入来自【本服务自己刚写出去的值】,
// 失败意味着代码有 bug 而不是外部输入有问题; 而 binuuid 的 Value 会拒绝
// 写入零值, 所以一个解析失败的 id 最终会在写库时炸掉, 而不是安静地存进去。
func mustParseUserID(s string) binuuid.ID {
	id, err := binuuid.Parse(s)
	if err != nil {
		return binuuid.Nil
	}
	return id
}
