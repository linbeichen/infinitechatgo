package service

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"infinitechatgo/common/common"
	dto2 "infinitechatgo/common/model/dto"
	"infinitechatgo/common/txctx"
	"infinitechatgo/common/utils"

	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/constants"
	"infinitechatgo/service/user/api/internal/types/dto"
	"infinitechatgo/service/user/model/apply_friend"
	"infinitechatgo/service/user/model/friend"
	"infinitechatgo/service/user/model/session"
	"infinitechatgo/service/user/model/user"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type FriendService struct {
	IUserService        *UserService
	ISessionService     *SessionService
	IUserSessionService *UserSessionService
	FriendModel         friend.FriendModel
	ApplyFriendModel    apply_friend.ApplyFriendModel
	rds                 *redis.Redis
	SqlConn             sqlx.SqlConn
	NotificationService *NotificationService
}

func NewFriendService(iUserService *UserService, iSessionService *SessionService, iUserSessionService *UserSessionService, friendModel friend.FriendModel, applyFriendModel apply_friend.ApplyFriendModel, rds *redis.Redis, sqlConn sqlx.SqlConn, notificationService *NotificationService) *FriendService {
	return &FriendService{
		IUserService:        iUserService,
		ISessionService:     iSessionService,
		IUserSessionService: iUserSessionService,
		FriendModel:         friendModel,
		ApplyFriendModel:    applyFriendModel,
		rds:                 rds,
		SqlConn:             sqlConn,
		NotificationService: notificationService,
	}
}

/**
 * 添加好友关系
 *
 * 处理流程：
 * 1. 验证用户存在性
 * 2. 检查是否已是好友关系
 * 3. 创建双向好友关系
 * 4. 创建会话和用户会话关系
 * 5. 发送Kafka通知
 *
 *  recipient 接收好友请求的用户 【to】
 *  friendId  申请添加的好友ID 【from】
 *  ModifyFriendApplicationResponse 响应对象
 */
func (fs *FriendService) AddFriend(ctx context.Context, recipient *user.User, friendId int64) dto.ModifyFriendApplicationResponse {
	common.ThrowIfWithMsg(friendId <= 0, common.ParamsError, "好友申请的发起者用户ID不存在")
	common.ThrowIfWithMsg(recipient.UserId <= 0, common.NotFoundError, "好友申请的接收者用户ID不存在")

	applicant, err1 := fs.IUserService.GetUserById(friendId)
	common.ThrowIfWithMsg(err1 != nil && !errors.Is(err1, sqlx.ErrNotFound), common.SystemError, "获取好友申请者信息失败")
	common.ThrowIfWithMsg(applicant == nil, common.NotFoundError, "好友申请者不存在")

	//检查是否已是好友关系
	friendRelation, err2 := fs.FriendModel.FindOneByUserIdFriendId(ctx, recipient.UserId, friendId)
	common.ThrowIfWithMsg(err2 != nil && !errors.Is(err2, friend.ErrNotFound), common.SystemError, "获取好友关系失败")
	common.ThrowIfWithMsg(friendRelation != nil, common.OperationError, "已经是好友关系")

	// ========== 事务开始 ==========
	sessionId := utils.NextId()
	err := txctx.WithTransaction(ctx, fs.SqlConn, func(ctx context.Context) error {
		//创建双向好友关系
		fs.createFriendRelations(ctx, recipient.UserId, friendId)
		//创建会话
		fs.ISessionService.CreateSession(ctx, &session.Session{
			SessionId:   sessionId,
			Name:        "",
			Type:        constants.SignalType,
			Status:      constants.StatusSuccess,
			CreatedTime: time.Now(),
			UpdatedTime: time.Now(),
		})

		//创建用户会话关系
		fs.IUserSessionService.CreateUserSessions(ctx, recipient.UserId, friendId, sessionId)
		return nil
	})

	// ========== 事务结束 ==========
	common.ThrowIfWithMsg(err != nil, common.SystemError, "添加好友失败")

	// 发送Kafka通知给申请者

	fs.sendNewSessionNotification(friendId, recipient, sessionId)

	//构建响应对象
	return dto.ModifyFriendApplicationResponse{
		UserId:      strconv.FormatInt(applicant.UserId, 10),
		SessionId:   strconv.FormatInt(sessionId, 10),
		SessionType: constants.SignalType,
		SessionName: applicant.Nickname,
		Avatar:      applicant.Avatar,
	}
}

// 拉黑好友
func (fs *FriendService) BlockFriend(ctx context.Context, userId, friendId int64) bool {
	// 校验 userId 和 friendId
	common.ThrowIfWithMsg(userId <= 0, common.ParamsError, "用户ID无效")
	common.ThrowIfWithMsg(friendId <= 0, common.ParamsError, "好友ID无效")

	// 1. 检查好友关系
	friendRelation, err := fs.FriendModel.FindOneByUserIdFriendId(ctx, userId, friendId)
	common.ThrowIfWithMsg(err != nil && !errors.Is(err, friend.ErrNotFound), common.SystemError, "查询好友关系失败")
	common.ThrowIfWithMsg(friendRelation == nil, common.NotFoundError, "好友关系不存在")
	common.ThrowIfWithMsg(friendRelation.UserId != userId, common.NoAuthError, "无权操作")

	// 2. 更新状态为拉黑
	err = fs.FriendModel.UpdateStatusByUserIdFriendId(ctx, userId, friendId, constants.Blocked.Code)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "拉黑好友失败")

	// 3. 清缓存
	fs.evictFriendCache(userId, friendId)
	return true
}

/*
 * 删除好友
 */
func (fs *FriendService) DeleteFriend(ctx context.Context, userId, friendId int64) bool {
	common.ThrowIfWithMsg(userId <= 0, common.ParamsError, "用户ID无效")
	common.ThrowIfWithMsg(friendId <= 0, common.ParamsError, "好友ID无效")

	err := txctx.WithTransaction(ctx, fs.SqlConn, func(ctx context.Context) error {
		// 1. 双向删除好友申请记录
		if err := fs.FriendModel.DeleteByBothDirectionsTx(ctx, userId, friendId); err != nil {
			return err
		}

		// 2. 双向删除好友关系
		if err := fs.FriendModel.DeleteByBothDirectionsTx(ctx, userId, friendId); err != nil {
			return err
		}
		// 3. 删除会话记录（查找并删除共同的单聊对话）
		fs.deleteSessionRecords(ctx, userId, friendId)
		return nil
	})

	common.ThrowIfWithMsg(err != nil, common.SystemError, "删除好友失败")
	// 4. 清除好友关系缓存
	fs.evictFriendCache(userId, friendId)
	return true
}

/*
 * 获取好友列表（分页 + 关键字搜索）
 */
func (fs *FriendService) GetFriends(ctx context.Context, userId string, pageNum, pageSize int32, key string) *dto2.PageResponse[dto.FriendDTO] {
	uid, err := strconv.ParseInt(userId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "用户ID格式错误")
	common.ThrowIfWithMsg(uid <= 0, common.ParamsError, "用户ID无效")

	// 1. 查询好友关系列表
	friendList, err := fs.FriendModel.FindListByUserId(ctx, uid)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "查询好友关系列表失败", err)

	if len(friendList) == 0 {
		return dto2.NewPageResponseFromAll([]dto.FriendDTO{}, int(pageNum), int(pageSize))
	}

	// 2. 获取好友ID 列表
	friendIds := make([]int64, 0, len(friendList))
	friendRelationMap := make(map[int64]*friend.Friend)
	for _, f := range friendList {
		friendIds = append(friendIds, f.FriendId)
		friendRelationMap[f.FriendId] = f
	}

	// 3. 查询好友用户信息
	var friendDTOList []dto.FriendDTO
	for _, fid := range friendIds {
		u, err := fs.IUserService.GetUserById(fid)
		if err != nil || u == nil {
			continue
		}

		// 关键字过滤
		if key != "" {
			nickname := u.Nickname
			phone := ""
			if u.Phone.Valid {
				phone = u.Phone.String
			}
			uidStr := strconv.FormatInt(u.UserId, 10)
			if !strings.Contains(nickname, key) && !strings.Contains(phone, key) && !strings.Contains(uidStr, key) {
				continue
			}
		}
		rel := friendRelationMap[fid]
		status := int64(-1)
		if rel != nil {
			status = rel.Status
		}

		// 查询会话ID
		sessionId := fs.findSessionBetweenUsers(ctx, uid, fid)

		friendDTOList = append(friendDTOList, dto.FriendDTO{
			UserId:    strconv.FormatInt(u.UserId, 10),
			Nickname:  u.Nickname,
			Avatar:    u.Avatar,
			Status:    status,
			SessionId: sessionId,
		})
	}

	return dto2.NewPageResponseFromAll(friendDTOList, int(pageNum), int(pageSize))
}

func (fs *FriendService) GetFriendDetails(ctx context.Context, userId string, friendId string) *types.FriendDetailVO {
	// 校验用户ID
	uid, err := strconv.ParseInt(userId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "用户ID格式错误")

	// 校验好友ID
	fid, err := strconv.ParseInt(friendId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "好友ID格式错误")

	// 获取好友用户信息
	friendUser, err := fs.IUserService.GetUserById(fid)
	common.ThrowIfWithMsg(err != nil && !errors.Is(err, user.ErrNotFound), common.SystemError, "查询用户信息失败")
	common.ThrowIfWithMsg(friendUser == nil, common.NotFoundError, "用户不存在")

	// 检查用户状态
	if friendUser.State == 1 {
		common.ThrowIfWithMsg(true, common.ForbiddenError, "该用户已被封禁")
	}
	if friendUser.State == 2 {
		common.ThrowIfWithMsg(true, common.NotFoundError, "该用户已注销")
	}

	// 构建详情 vo
	phone := ""
	if friendUser.Phone.Valid {
		phone = friendUser.Phone.String
	}

	vo := &types.FriendDetailVO{
		UserId:    strconv.FormatInt(friendUser.UserId, 10),
		Nickname:  friendUser.Nickname,
		Avatar:    friendUser.Avatar,
		Email:     friendUser.Email.String,
		Phone:     phone,
		Signature: friendUser.Description.String,
		Gender:    int32(friendUser.Gender),
	}

	// 填充会话ID
	vo.SessionId = fs.findSessionBetweenUsers(ctx, uid, fid)

	// 填充好友状态
	friendRelation, err := fs.FriendModel.FindOneByUserIdFriendId(ctx, uid, fid)
	if err == nil && friendRelation != nil {
		vo.Status = int32(friendRelation.Status)
	} else {
		vo.Status = -1
	}

	return vo
}

/*
 * 根据关键词搜索用户（手机号或者邮箱）
 */
func (fs *FriendService) SearchUserByKeyword(ctx context.Context, userId string, keyword string) *types.FriendDetailVO {
	common.ThrowIfWithMsg(keyword == "", common.ParamsError, "搜索关键词不能为空")

	var foundUser *user.User
	var err error

	if constants.PhoneRegex.MatchString(keyword) {
		foundUser, err = fs.IUserService.userModel.FindOneByPhone(ctx, sql.NullString{String: keyword, Valid: true})
	} else if constants.EmailRegex.MatchString(keyword) {
		// FindOneByEmail(ctx, keyword)
		foundUser, err = fs.IUserService.userModel.FindOneByEmail(ctx, sql.NullString{String: keyword, Valid: true})
	} else {
		common.ThrowIfWithMsg(true, common.ParamsError, "请输入有效的手机号或邮箱")
	}

	common.ThrowIfWithMsg(err != nil && !errors.Is(err, user.ErrNotFound), common.SystemError, "搜索用户失败")
	common.ThrowIfWithMsg(foundUser == nil, common.NotFoundError, "用户不存在")

	return fs.GetFriendDetails(ctx, userId, strconv.FormatInt(foundUser.UserId, 10))
}

/*
 * 发送新会话通知给申请者
 *
 * 好友申请被通过后，通知申请者有新的会话创建
 * 通知内容包含接收者（recipient）的昵称和头像，用于申请者的聊天列表展示
 */
func (fs *FriendService) sendNewSessionNotification(friendId int64, recipient *user.User, sessionId int64) {
	if fs.NotificationService == nil {
		common.Errorf("NotificationService 未初始化，跳过发送新会话通知")
		return
	}

	notification := dto.NewSessionNotificationDTO{
		SessionName: recipient.Nickname,
		Avatar:      recipient.Avatar,
	}

	// goroutine 异步发送
	go func() {
		defer func() {
			if r := recover(); r != nil {
				common.Errorf("发送新会话通知异常，申请者ID: %d, 会话ID: %d, 错误: %v", friendId, sessionId, r)
			}
		}()

		fs.NotificationService.PushNewSession(
			recipient.UserId,            // senderId
			friendId,                    // userId（接收通知的人）
			sessionId,                   // 新会话ID
			constants.SessionTypeSignal, // 单聊
			notification,
		)

		common.Infof("发送新会话通知成功，申请者ID: %d, 会话ID: %d", friendId, sessionId)
	}()
}

/*
创建双向好友关系
userId 当前用户ID
friendId 好友用户ID
*/
func (fs *FriendService) createFriendRelations(ctx context.Context, userId int64, friendId int64) {
	friend1 := &friend.Friend{
		UserId:      userId,
		FriendId:    friendId,
		Status:      constants.Normal.Code,
		CreatedTime: time.Now(),
		UpdatedTime: time.Now(),
	}

	friend2 := &friend.Friend{
		UserId:      friendId,
		FriendId:    userId,
		Status:      constants.Normal.Code,
		CreatedTime: time.Now(),
		UpdatedTime: time.Now(),
	}

	err := txctx.WithTransaction(ctx, fs.SqlConn, func(ctx context.Context) error {
		_, err1 := fs.FriendModel.InsertTx(ctx, friend1)
		_, err2 := fs.FriendModel.InsertTx(ctx, friend2)
		if err1 != nil {
			return err1
		}
		if err2 != nil {
			return err2
		}
		return nil
	})

	common.ThrowIfWithMsg(err != nil, common.SystemError, "添加好友关系失败")
}

func (fs *FriendService) findSessionBetweenUsers(ctx context.Context, userId, friendId int64) string {
	conn := fs.SqlConn
	var sessionId int64
	query := `SELECT us1.session_id FROM user_session us1 
		INNER JOIN user_session us2 ON us1.session_id = us2.session_id
		INNER JOIN session s ON us1.session_id = s.session_id
		WHERE us1.user_id = ? AND us2.user_id = ? AND s.type = 0
		LIMIT 1`
	err := conn.QueryRowCtx(ctx, &sessionId, query, userId, friendId)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(sessionId, 10)
}

// 清除双向好友关系缓存
func (fs *FriendService) evictFriendCache(userId, friendId int64) {
	if fs.rds == nil {
		return
	}

	key1 := constants.FriendStatusKeyPrefix + strconv.FormatInt(userId, 10) + ":" + strconv.FormatInt(friendId, 10)
	key2 := constants.FriendStatusKeyPrefix + strconv.FormatInt(friendId, 10) + ":" + strconv.FormatInt(userId, 10)

	fs.rds.Del(key1)
	fs.rds.Del(key2)
}

// 删除两个用户间的单聊会话记录
func (fs *FriendService) deleteSessionRecords(ctx context.Context, userId, friendId int64) {
	conn := fs.SqlConn
	// 查找共同的单聊会话ID
	var sessionIds []int64
	query := `SELECT us1.session_id FROM user_session us1
		INNER JOIN user_session us2 ON us1.session_id = us2.session_id
		INNER JOIN session s ON us1.session_id = s.session_id
		WHERE us1.user_id = ? AND us2.user_id = ? AND s.type = 0`

	if session := txctx.GetSession(ctx); session != nil {
		_ = session.QueryRowsCtx(ctx, &sessionIds, query, userId, friendId)
		if len(sessionIds) > 0 {
			for _, sid := range sessionIds {
				_, _ = session.ExecCtx(ctx, "delete from `user_session` where `session_id` = ?", sid)
				_, _ = session.ExecCtx(ctx, "delete from `session` where `id` = ?", sid)
			}
		}
	} else {
		_ = conn.QueryRowsCtx(ctx, &sessionIds, query, userId, friendId)
		if len(sessionIds) > 0 {
			for _, sid := range sessionIds {
				_, _ = conn.ExecCtx(ctx, "delete from `user_session` where `session_id` = ?", sid)
				_, _ = conn.ExecCtx(ctx, "delete from `session` where `id` = ?", sid)
			}
		}
	}
}

func (fs *FriendService) UnblockFriend(ctx context.Context, userId, friendId int64) bool {
	common.ThrowIfWithMsg(userId <= 0, common.ParamsError, "用户ID无效")
	common.ThrowIfWithMsg(friendId <= 0, common.ParamsError, "好友ID无效")

	// 1. 检查好友关系
	friendRelation, err := fs.FriendModel.FindOneByUserIdFriendId(ctx, userId, friendId)
	common.ThrowIfWithMsg(err != nil && !errors.Is(err, friend.ErrNotFound), common.SystemError, "查询好友关系失败")
	common.ThrowIfWithMsg(friendRelation == nil, common.NotFoundError, "好友关系不存在")
	common.ThrowIfWithMsg(friendRelation.UserId != userId, common.NoAuthError, "无权操作")
	common.ThrowIfWithMsg(friendRelation.Status != constants.Blocked.Code, common.OperationError, "该好友未被拉黑")

	// 2. 更新状态为正常
	err = fs.FriendModel.UpdateStatusByUserIdFriendId(ctx, userId, friendId, constants.Normal.Code)
	common.ThrowIfWithMsg(err != nil, common.SystemError, "取消拉黑失败")

	// 3. 清缓存
	fs.evictFriendCache(userId, friendId)
	return true
}
