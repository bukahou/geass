package admin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/bukahou/geass/pkg/binuuid"
	"github.com/bukahou/geass/pkg/operationlog"
)

const (
	operationPageSize = 20
	operationSampled  = 3 // 列表里每次操作给前几个对象的名字
)

// ErrOperationNotFound 没有这次操作。
var ErrOperationNotFound = errors.New("没有这次操作")

type subjectKind int

const (
	subjectOther subjectKind = iota // 认不出的种类
	subjectWork
	subjectAccount
	subjectAddress
	subjectCache
)

// OperationSubject 一次操作里的一个对象。Name: 作品的标题 / 账号的显示名 / IP / 哪一份缓存 (空 = 全部); 不在了的给编号。
type OperationSubject struct {
	Kind   subjectKind
	Work   workRef    // 作品才有
	UserID binuuid.ID // 账号才有
	Name   string
	Gone   bool
}

// Operation 一次操作, 批量的合成一条。
type Operation struct {
	operationHead
	Kind       operationKind
	Lead, Tail string
	Actor      *AccountName // nil = 账号已经不在了
	Samples    []OperationSubject
}

// OperationPage 操作记录的一页。
type OperationPage struct {
	Operations []Operation
	Total      int64
	PageCount  int32
}

// OperationDetail 展开后的一个对象。
type OperationDetail struct {
	Subject OperationSubject
	Changes []OperationChange
}

// ListOperations kind 为零值 = 全部。页码超过最后一页时为空。
func (s *Service) ListOperations(ctx context.Context, kind operationKind, page int32) (OperationPage, error) {
	var actions []string
	if kind != 0 {
		if actions = actionsOf(kind); len(actions) == 0 {
			return OperationPage{}, invalidQueryError("不认识的分类")
		}
	}
	if page < 1 {
		return OperationPage{}, invalidQueryError("页码从 1 开始")
	}
	total, err := s.repo.CountOperations(ctx, actions)
	if err != nil {
		return OperationPage{}, err
	}
	out := OperationPage{Total: total, PageCount: int32(max(math.Ceil(float64(total)/operationPageSize), 1))}
	heads, err := s.repo.ListOperations(ctx, actions, (int(page)-1)*operationPageSize, operationPageSize)
	if err != nil {
		return OperationPage{}, err
	}
	ids, actors := make([]binuuid.ID, len(heads)), make([]binuuid.ID, len(heads))
	for i, h := range heads {
		ids[i], actors[i] = h.OperationID, h.ActorID
	}
	samples, err := s.repo.ListOperationSamples(ctx, ids, operationSampled)
	if err != nil {
		return OperationPage{}, err
	}
	keys, err := s.repo.ListOperationKeys(ctx, ids)
	if err != nil {
		return OperationPage{}, err
	}
	var rows []operationRow
	for _, id := range ids {
		rows = append(rows, samples[id]...)
	}
	subjects, err := s.nameSubjects(ctx, rows)
	if err != nil {
		return OperationPage{}, err
	}
	names, err := s.repo.listAccountNames(ctx, actors)
	if err != nil {
		return OperationPage{}, err
	}
	for _, h := range heads {
		op := Operation{operationHead: h, Lead: h.Action}
		n := len(samples[h.OperationID])
		op.Samples, subjects = subjects[:n], subjects[n:]
		if rule, ok := operationRules[h.Action]; ok && n > 0 {
			op.Kind = rule.kind
			op.Lead, op.Tail = rule.sentence(samples[h.OperationID][0], keys[h.OperationID])
		}
		if name, ok := names[h.ActorID]; ok {
			op.Actor = &name
		}
		out.Operations = append(out.Operations, op)
	}
	return out, nil
}

// GetOperation 一次操作里每个对象改前改后。
func (s *Service) GetOperation(ctx context.Context, id binuuid.ID) ([]OperationDetail, error) {
	rows, err := s.repo.GetOperationRows(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrOperationNotFound
	}
	subjects, err := s.nameSubjects(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]OperationDetail, len(rows))
	for i, row := range rows {
		out[i].Subject = subjects[i]
		if rule, ok := operationRules[row.Action]; ok {
			out[i].Changes = rule.changes(row)
		}
	}
	return out, nil
}

// nameSubjects 把记录里的编号换成名字, 与 rows 一一对应。作品与账号各批量查一次。
func (s *Service) nameSubjects(ctx context.Context, rows []operationRow) ([]OperationSubject, error) {
	out := make([]OperationSubject, len(rows))
	var (
		works []workRef
		users []binuuid.ID
	)
	for i, row := range rows {
		out[i] = subjectOf(row)
		switch out[i].Kind {
		case subjectWork:
			works = append(works, out[i].Work)
		case subjectAccount:
			users = append(users, out[i].UserID)
		}
	}
	titles, err := s.repo.listWorkNames(ctx, works)
	if err != nil {
		return nil, err
	}
	names, err := s.repo.listAccountNames(ctx, users)
	if err != nil {
		return nil, err
	}
	for i := range out {
		switch o := &out[i]; o.Kind {
		case subjectWork:
			if title, ok := titles[o.Work]; ok {
				o.Name = title.Title
			} else {
				o.Name, o.Gone = fmt.Sprintf("#%d", o.Work.ID), true
			}
		case subjectAccount:
			if name, ok := names[o.UserID]; ok {
				o.Name = name.Name
			} else {
				o.Name, o.Gone = o.UserID.String(), true
			}
		}
	}
	return out, nil
}

// subjectOf 记录里的种类与编号认成对象; 编号不合格的当成认不出的种类, 原样显示。
func subjectOf(row operationRow) OperationSubject {
	switch row.TargetType {
	case operationlog.TargetUser:
		if id, err := binuuid.Parse(row.TargetID); err == nil {
			return OperationSubject{Kind: subjectAccount, UserID: id}
		}
	case operationlog.TargetAddress:
		return OperationSubject{Kind: subjectAddress, Name: row.TargetID}
	case cacheTarget:
		if row.TargetID == cacheEverything {
			return OperationSubject{Kind: subjectCache}
		}
		return OperationSubject{Kind: subjectCache, Name: row.TargetID}
	default:
		if _, err := lookupMediaTable(row.TargetType); err == nil {
			if id, err := strconv.ParseInt(row.TargetID, 10, 64); err == nil {
				return OperationSubject{Kind: subjectWork, Work: workRef{MediaType: row.TargetType, ID: id}}
			}
		}
	}
	return OperationSubject{Kind: subjectOther, Name: row.TargetType + " " + row.TargetID}
}
