package service

import (
	"context"
	"strconv"
	"time"

	"infinitechatgo/common/common"
	dto2 "infinitechatgo/common/model/dto"
	"infinitechatgo/common/txctx"
	"infinitechatgo/common/utils"

	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/constants"
	"infinitechatgo/service/user/api/internal/types/dto"
	"infinitechatgo/service/user/model/friend"
	"infinitechatgo/service/user/model/session"
	"infinitechatgo/service/user/model/user_session"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	RoleGroupOwner  = 0
	RoleGroupAdmin  = 1
	RoleGroupMember = 2

	DefaultGroupAvatar = "default_group_avatar.png"
)

type GroupService struct {
	UserService         *UserService
	FriendModel         friend.FriendModel
	SessionModel        session.SessionModel
	UserSessionModel    user_session.UserSessionModel
	NotificationService *NotificationService
	SqlConn             sqlx.SqlConn
}

func NewGroupService(userService *UserService, friendModel friend.FriendModel, sessionModel session.SessionModel, userSessionModel user_session.UserSessionModel, notificationService *NotificationService, sqlConn sqlx.SqlConn) *GroupService {
	return &GroupService{
		UserService:         userService,
		FriendModel:         friendModel,
		SessionModel:        sessionModel,
		UserSessionModel:    userSessionModel,
		NotificationService: notificationService,
		SqlConn:             sqlConn,
	}
}

type CreateGroupResponse struct {
	SessionId       string   `json:"sessionId"`
	SessionName     string   `json:"sessionName"`
	SessionType     int      `json:"sessionType"`
	Avatar          string   `json:"avatar"`
	CreatorId       string   `json:"creatorId"`
	MembersCount    int      `json:"membersCount"`
	FailedMemberIds []string `json:"failedMemberIds"`
}

// 拼接群成员昵称作为群名称，最多16个字符
func (gs *GroupService) generateGroupName(creatorId int64, memberIds []int64) string {
	allIds := append([]int64{creatorId}, memberIds...)
	var name string
	for _, id := range allIds {
		u, err := gs.UserService.GetUserById(id)
		if err != nil || u == nil {
			continue
		}
		if name != "" {
			name += "、"
		}
		name += u.Nickname + " "
		if len([]rune(name)) >= 16 {
			name = string([]rune(name)[:16])
			break
		}
	}
	return name
}

// 从候选好友中筛选出正常好友
func (gs *GroupService) filterFriends(ctx context.Context, userId int64, candidateIds []int64, failedStrIds *[]string) []int64 {
	var valid []int64
	for _, cid := range candidateIds {
		rel, err := gs.FriendModel.FindOneByUserIdFriendId(ctx, userId, cid)
		if err != nil || rel == nil || rel.Status != constants.Normal.Code {
			if failedStrIds != nil {
				*failedStrIds = append(*failedStrIds, strconv.FormatInt(cid, 10))
			}
			continue
		}
		valid = append(valid, cid)
	}
	return valid
}

func (gs *GroupService) CreateGroup(ctx context.Context, req *types.CreateGroupRequest) *CreateGroupResponse {
	creatorId := req.CreatorId
	memberIds := req.MemberIds
	// 校验 creatorId 和 memberIds 是否为空
	common.ThrowIfWithMsg(creatorId <= 0, common.ParamsError, "创建者ID不能为空")
	common.ThrowIfWithMsg(len(memberIds) == 0, common.ParamsError, "群成员ID列表不能为空")

	// 验证创建者
	creator, err := gs.UserService.GetUserById(creatorId)
	common.ThrowIfWithMsg(err != nil || creator == nil || creator.State != 0, common.NotFoundError, "用户不存在或者异常")

	// 验证好友关系，过滤无效成员
	var failedIds []string
	validIds := gs.filterFriends(ctx, creatorId, memberIds, &failedIds)
	common.ThrowIfWithMsg(len(validIds) == 0, common.OperationError, "没有有效的好友可加入群聊")

	sessionId := utils.NextId()
	groupName := gs.generateGroupName(creatorId, validIds)
	membersCount := len(validIds) + 1

	// 事务：创建session + user_session
	err = txctx.WithTransaction(ctx, gs.SqlConn, func(ctx context.Context) error {
		gs.SessionModel.InsertTx(ctx, &session.Session{
			SessionId:   sessionId,
			Name:        groupName,
			Type:        constants.MessageType,
			Status:      constants.StatusSuccess,
			Avatar:      DefaultGroupAvatar,
			CreatedTime: time.Now(),
			UpdatedTime: time.Now(),
		})
		// 创建者 user_session
		gs.UserSessionModel.InsertTx(ctx, &user_session.UserSession{
			UserId:      creatorId,
			SessionId:   sessionId,
			Role:        RoleGroupOwner,
			Status:      constants.StatusSuccess,
			CreatedTime: time.Now(),
			UpdatedTime: time.Now(),
		})
		// 成员 user_session
		for _, mid := range validIds {
			gs.UserSessionModel.InsertTx(ctx, &user_session.UserSession{
				UserId:      mid,
				SessionId:   sessionId,
				Role:        RoleGroupMember,
				Status:      constants.StatusSuccess,
				CreatedTime: time.Now(),
				UpdatedTime: time.Now(),
			})
		}
		return nil
	})

	common.ThrowIfWithMsg(err != nil, common.SystemError, "创建群聊失败")

	// 推送通知
	notification := dto.NewGroupSessionNotificationDTO{
		SessionName:  groupName,
		Avatar:       DefaultGroupAvatar,
		CreatorId:    creatorId,
		MembersCount: membersCount,
	}
	for _, mid := range validIds {
		go func(uid int64) {
			defer func() { recover() }()
			if gs.NotificationService != nil {
				gs.NotificationService.PushGroupNewSession(uid, sessionId, notification)
			}
		}(mid)
	}
	return &CreateGroupResponse{
		SessionId:       strconv.FormatInt(sessionId, 10),
		SessionName:     groupName,
		SessionType:     constants.MessageType,
		Avatar:          DefaultGroupAvatar,
		CreatorId:       strconv.FormatInt(creatorId, 10),
		MembersCount:    membersCount,
		FailedMemberIds: failedIds,
	}
}

// 处理退出群聊请求
func (gs *GroupService) ExitGroup(ctx context.Context, req *types.GroupExitRequestDTO) bool {
	sessionId := req.SessionId
	userId := req.UserId
	// 校验id不能为空
	common.ThrowIfWithMsg(sessionId <= 0, common.ParamsError, "会话ID不能为空")
	common.ThrowIfWithMsg(userId <= 0, common.ParamsError, "用户ID不能为空")
	// 校验群聊会话
	gs.validateGroupSession(ctx, sessionId)
	//
	us, err := gs.UserSessionModel.FindOne(ctx, userId, sessionId)
	common.ThrowIfWithMsg(err != nil || us == nil, common.NotFoundError, "您不在群聊中")

	// 群主不能退出（需要先转让）
	common.ThrowIfWithMsg(us.Role == RoleGroupOwner, common.OperationError, "群主不能退出群聊，请先转让群主")

	err = gs.UserSessionModel.DeleteTx(ctx, userId, sessionId)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "退出群聊失败")

	return true
}

// 群成员DTO
type GroupMemberDTO struct {
	UserId   string `json:"userId"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Role     int64  `json:"role"`
}

// 获取群成员列表
func (gs *GroupService) GetGroupMembers(ctx context.Context, sessionId int64, pageNum, pageSize int32) *dto2.PageResponse[GroupMemberDTO] {
	common.ThrowIfWithMsg(sessionId <= 0, common.ParamsError, "会话ID不能为空")

	// 1. 查询总数
	var total int64
	query := "select count(*) from `user_session` where  `session_id` = ? and `status` = 0"
	err := gs.SqlConn.QueryRowCtx(ctx, &total, query, sessionId)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询群成员数量失败")

	// 空数据直接返回
	if total == 0 {
		return dto2.NewPageResponse([]GroupMemberDTO{}, total, int(pageNum), int(pageSize))
	}

	// 2. 分页查询
	offset := (pageNum - 1) * pageSize
	var userSessions []user_session.UserSession
	query = "select `user_id`, `session_id`, `role`, `status`, `created_time`, `updated_time` from `user_session` where `session_id` = ? and `status` = 0 order by `role` asc, `created_time` asc limit ?, ?"
	err = gs.SqlConn.QueryRowsCtx(ctx, &userSessions, query, sessionId, offset, pageSize)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询群成员失败")

	// 3. 组装 DTO
	var list []GroupMemberDTO
	for _, us := range userSessions {
		u, err := gs.UserService.GetUserById(us.UserId)
		if err != nil || u == nil {
			continue
		}
		list = append(list, GroupMemberDTO{
			UserId:   strconv.FormatInt(us.UserId, 10),
			Nickname: u.Nickname,
			Avatar:   u.Avatar,
			Role:     us.Role,
		})
	}
	return dto2.NewPageResponse(list, total, int(pageNum), int(pageSize))
}

// 获取群聊人数
func (gs *GroupService) GetGroupMemberCount(ctx context.Context, sessionId int64) int {
	common.ThrowIfWithMsg(sessionId <= 0, common.ParamsError, "会话ID不能为空")

	var count int
	countQuery := "select count(*) from `user_session` where `session_id` = ? and `status` = 0"
	err := gs.SqlConn.QueryRowCtx(ctx, &count, countQuery, sessionId)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询群成员数量失败")
	return count
}

type UserGroupDTO struct {
	SessionId   string `json:"sessionId"`
	SessionName string `json:"sessionName"`
	Avatar      string `json:"avatar"`
	CreatorId   string `json:"creatorId"`
	Role        int64  `json:"role"`
	MemberCount int    `json:"memberCount"`
	CreatedTime string `json:"createdTime"`
}

func (gs *GroupService) GetUserGroups(ctx context.Context, userId int64, pageNum, pageSize int32) *dto2.PageResponse[UserGroupDTO] {
	common.ThrowIfWithMsg(userId <= 0, common.ParamsError, "用户ID不能为空")
	// 获取总数
	var total int64
	countQuery := `SELECT COUNT(*) 
		FROM user_session us INNER JOIN session s ON us.session_id = s.session_id 
		WHERE us.user_id = ? AND s.status = 0 AND s.type = 1`
	err := gs.SqlConn.QueryRowCtx(ctx, &total, countQuery, userId)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询用户群聊数量失败")

	// 空数据直接返回
	if total == 0 {
		return dto2.NewPageResponse([]UserGroupDTO{}, total, int(pageNum), int(pageSize))
	}

	// 2. 分页查询
	offset := (pageNum - 1) * pageSize
	var userSessions []user_session.UserSession
	query := `SELECT us.user_id, us.session_id, us.role, us.status, us.created_time, us.updated_time
	    FROM user_session us INNER JOIN session s ON us.session_id = s.session_id
		WHERE us.user_id = ? AND us.status = 0 AND s.type = 1
		ORDER BY us.created_time DESC
		LIMIT ?, ?`
	err = gs.SqlConn.QueryRowsCtx(ctx, &userSessions, query, userId, offset, pageSize)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询用户群聊列表失败")

	// 3. 组装DTO
	var list []UserGroupDTO
	for _, us := range userSessions {
		sess, err := gs.SessionModel.FindOne(ctx, us.SessionId)
		if err != nil || sess == nil {
			continue
		}

		// 查找群主
		creatorId := ""
		var ownerUserId int64
		_ = gs.SqlConn.QueryRowCtx(ctx, &ownerUserId, "select `user_id` froom `user_session` where `session_id` = ? and `role` = 0 limit 1", us.SessionId)
		if ownerUserId > 0 {
			creatorId = strconv.FormatInt(ownerUserId, 10)
		}

		// 查成员数
		var memberCount int
		_ = gs.SqlConn.QueryRowCtx(ctx, &memberCount, "select count(*) from `user_session` where `session_id` = ? and `status` = 0", us.SessionId)

		list = append(list, UserGroupDTO{
			SessionId:   strconv.FormatInt(us.SessionId, 10),
			SessionName: sess.Name,
			Avatar:      sess.Avatar,
			CreatorId:   creatorId,
			Role:        us.Role,
			MemberCount: memberCount,
			CreatedTime: us.CreatedTime.Format(time.DateTime),
		})
	}
	return dto2.NewPageResponse(list, total, int(pageNum), int(pageSize))
}

// 邀请用户加入群聊
func (gs *GroupService) InviteGroup(ctx context.Context, req *types.InviteGroupRequest) *types.InviteGroupResponse {
	sessionId := req.SessionId
	inviterId := req.InviterId
	candidateIds := req.InviteeIds

	common.ThrowIfWithMsg(sessionId <= 0, common.ParamsError, "群聊ID不能为空")
	common.ThrowIfWithMsg(inviterId <= 0, common.ParamsError, "邀请人ID不能为空")
	common.ThrowIfWithMsg(len(candidateIds) == 0, common.ParamsError, "邀请人ID列表不能为空")

	// 校验会话
	sess := gs.validateGroupSession(ctx, sessionId)

	// 校验邀请人权限
	gs.validatePermission(ctx, sessionId, inviterId)

	var failedIds []int64
	///过滤非好友成员
	validIds := gs.filterFriends(ctx, inviterId, candidateIds, nil)
	// 过滤已存在的群成员
	validIds = gs.filterExistingMembers(ctx, sessionId, validIds, &failedIds)
	common.ThrowIfWithMsg(len(validIds) == 0, common.OperationError, "没有有效的好友可加入群聊")

	// 把邀请人加入群组，建立对应的 UserSessionModel 记录
	var successIds []int64
	for _, cid := range validIds {
		_, err := gs.UserSessionModel.Insert(ctx, &user_session.UserSession{
			UserId:      cid,
			SessionId:   sessionId,
			Role:        RoleGroupMember,
			Status:      constants.StatusSuccess,
			CreatedTime: time.Now(),
			UpdatedTime: time.Now(),
		})
		if err != nil {
			// 如果失败，把对应的邀请人ID加入到失败列表中
			failedIds = append(failedIds, cid)
			continue
		}
		// 如果成功，把对应的邀请人ID加入到成功列表中
		successIds = append(successIds, cid)

		// 推送通知
		go func(uid int64) {
			defer func() { recover() }()
			if gs.NotificationService != nil {
				gs.NotificationService.PushGroupNewSession(uid, sessionId, dto.NewGroupSessionNotificationDTO{
					SessionName:  sess.Name,
					Avatar:       sess.Avatar,
					CreatorId:    inviterId,
					MembersCount: len(successIds) + 1,
				})
			}
		}(cid)
	}
	return &types.InviteGroupResponse{
		SuccessIds: successIds,
		FailedIds:  failedIds,
	}
}

// 把成员踢出群聊
func (gs *GroupService) KickGroupMembers(ctx context.Context, req *types.KickGroupMembersRequest) *types.KickGroupMembersResponse {
	sessionId, err := strconv.ParseInt(req.SessionId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "会话ID格式错误")

	operatorId := req.OperatorId
	memberIds := req.MemberIds

	// 校验群聊是否存在
	gs.validateGroupSession(ctx, sessionId)

	// 获取操作者权限
	opSession, err := gs.UserSessionModel.FindOne(ctx, operatorId, sessionId)
	common.ThrowIfWithMsg(err != nil || opSession == nil, common.NotFoundError, "您不在该群聊中")
	opRole := opSession.Role

	var successIds []string
	for _, mid := range memberIds {
		// 不能踢自己
		if mid == operatorId {
			continue
		}
		ms, err := gs.UserSessionModel.FindOne(ctx, mid, sessionId)
		if err != nil || ms == nil {
			continue
		}
		// 权限校验
		if opRole == RoleGroupOwner || (opRole == RoleGroupAdmin && ms.Role == RoleGroupMember) {
			_ = gs.UserSessionModel.DeleteTx(ctx, mid, sessionId)
			successIds = append(successIds, strconv.FormatInt(mid, 10))
		}
	}

	// 推送踢人通知
	if len(successIds) > 0 && gs.NotificationService != nil {
		kickedIds := make([]int64, 0, len(successIds))
		for _, s := range successIds {
			id, _ := strconv.ParseInt(s, 10, 64)
			kickedIds = append(kickedIds, id)
		}

		for _, uid := range kickedIds {
			go func(u int64) {
				defer func() { recover() }()
				if gs.NotificationService != nil {
					gs.NotificationService.PushGroupKickNotification(u, sessionId, dto.GroupKickNotificationDTO{
						MemberIds:  kickedIds,
						OperatorId: operatorId,
					})
				}
			}(uid)
		}
	}

	return nil
}

// 验证群聊是否存在
func (gs *GroupService) validateGroupSession(ctx context.Context, sessionId int64) *session.Session {
	session, err := gs.SessionModel.FindOne(ctx, sessionId)
	common.ThrowIfWithMsg(err != nil || session == nil, common.NotFoundError, "群聊不存在")
	return session
}

// 过滤已存在的群成员
func (gs *GroupService) filterExistingMembers(ctx context.Context, sessionId int64, candidateIds []int64, failedIds *[]int64) []int64 {
	var valid []int64
	for _, cid := range candidateIds {
		us, err := gs.UserSessionModel.FindOne(ctx, cid, sessionId)
		if err != nil || us == nil {
			if failedIds != nil {
				*failedIds = append(*failedIds, cid)
			}
			continue
		}
		valid = append(valid, cid)
	}
	return valid
}

// 验证用户群聊权限
func (gs *GroupService) validatePermission(ctx context.Context, sessionId, userId int64) {
	us, err := gs.UserSessionModel.FindOne(ctx, userId, sessionId)
	common.ThrowIfWithMsg(err != nil || us == nil, common.ParamsError, "用户不在群聊中")
	common.ThrowIfWithMsg(us.Role != RoleGroupOwner && us.Role != RoleGroupAdmin, common.NoAuthError, "只有群主或者管理员才能执行此操作")
}
