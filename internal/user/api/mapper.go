package api

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/bukahou/geass-v3/gen/user/v1"
	"github.com/bukahou/geass-v3/internal/user/model"
)

// ============ User → Proto ============

func userToProto(u *model.User) *userv1.User {
	if u == nil {
		return nil
	}
	return &userv1.User{
		Id:            u.ID,
		Username:      u.Username,
		Name:          u.Name,
		Email:         u.Email,
		AvatarUrl:     u.AvatarURL,
		Avatar:        u.Avatar,
		Status:        u.Status,
		LastLoginAt:   timestampPtrOrNil(u.LastLoginAt),
		LoginCount:    u.LoginCount,
		EmailVerified: u.EmailVerified,
		Role:          u.Role,
		CreatedAt:     timestampOrNil(u.CreatedAt),
		UpdatedAt:     timestampOrNil(u.UpdatedAt),
		AuthType:      u.AuthType,
		UpstreamEmail: u.UpstreamEmail,
	}
}

func usersToProto(items []*model.User) []*userv1.User {
	result := make([]*userv1.User, len(items))
	for i, u := range items {
		result[i] = userToProto(u)
	}
	return result
}

// ============ Session → Proto ============

func sessionToProto(s *model.Session) *userv1.Session {
	if s == nil {
		return nil
	}
	return &userv1.Session{
		Id:           s.ID,
		UserId:       s.UserID,
		DeviceInfo:   s.DeviceInfo,
		IpAddress:    s.IPAddress,
		UserAgent:    s.UserAgent,
		ExpiresAt:    timestampOrNil(s.ExpiresAt),
		CreatedAt:    timestampOrNil(s.CreatedAt),
		LastActiveAt: timestampOrNil(s.LastActiveAt),
		IsValid:      s.IsValid,
	}
}

func sessionsToProto(items []*model.Session) []*userv1.Session {
	result := make([]*userv1.Session, len(items))
	for i, s := range items {
		result[i] = sessionToProto(s)
	}
	return result
}

// ============ Setting ↔ Proto ============

func settingToProto(s *model.Setting) *userv1.Settings {
	if s == nil {
		return nil
	}
	return &userv1.Settings{
		UserId:               s.UserID,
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
		UserID:               p.GetUserId(),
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
		UserId:           s.UserID,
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
		UserId:        r.UserID,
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
