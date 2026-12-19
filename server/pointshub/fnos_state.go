package pointshub

import (
	"github.com/TechFunWay/fungo/core/database"
	"github.com/TechFunWay/fungo/core/response"
	"github.com/TechFunWay/fungo/core/sysconfig"
	"github.com/TechFunWay/fungo/core/user"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handleFnOSLoginState 是统一登录页「使用 NAS 登录」授权的第一步：
// 只读当前飞牛身份以及它是否绑定过管理员账号（users）或成员（members），
// 不创建、不绑定、不发令牌。登录页据此决定直接登录 / 未绑定三分支。
func handleFnOSLoginState(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !user.IsFnOSGatewayRequest(c.Request) {
			response.ErrorNotFound(c, "接口不存在")
			return
		}
		identity, ok := user.GatewayFnOSIdentity(c)
		if !ok {
			response.ErrorUnauthorized(c, "请从飞牛入口使用飞牛登录")
			return
		}
		var adminBound, memberBound, userCount int64
		db.Model(&database.User{}).Where("fn_os_user_id = ?", identity.UserID).Count(&adminBound)
		db.Model(&Member{}).Where("fn_os_user_id = ?", identity.UserID).Count(&memberBound)
		db.Model(&database.User{}).Count(&userCount)
		allowRegister := false
		if v, err := sysconfig.GetConfig(db, "allow_register", 0); err == nil && v == "true" {
			allowRegister = true
		}
		response.Success(c, gin.H{
			"fnos_username":        identity.Username,
			"fnos_is_admin":        identity.IsAdmin,
			"admin_bound":          adminBound > 0,
			"member_bound":         memberBound > 0,
			"first_admin_required": userCount == 0,
			"can_register":         userCount == 0 || allowRegister,
			"auto_username":        user.DeriveFreeFnOSUsername(db, identity.Username),
		})
	}
}
