package controller

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// providerParams returns map with Provider key for i18n templates
func providerParams(name string) map[string]any {
	return map[string]any{"Provider": name}
}

// GenerateOAuthCode generates a state code for OAuth CSRF protection
func GenerateOAuthCode(c *gin.Context) {
	session := sessions.Default(c)
	state := common.GetRandomString(12)
	affCode := strings.TrimSpace(c.Query("aff"))
	isRegistration := c.Query("registration") == "true"
	if isRegistration && affCode != "" {
		session.Set("aff", affCode)
	} else {
		session.Delete("aff")
	}
	session.Set("oauth_state", state)
	err := session.Save()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    state,
	})
}

func getOAuthRegistrationCredential(c *gin.Context) string {
	session := sessions.Default(c)
	credential, _ := session.Get("aff").(string)
	return strings.TrimSpace(credential)
}

func isOAuthRegistrationEnabled() bool {
	return common.RegisterEnabled && common.OAuthRegisterEnabled
}

type GitHubAccountAgeTooYoungError struct {
	Params map[string]any
}

func (e *GitHubAccountAgeTooYoungError) Error() string {
	return i18n.MsgOAuthGitHubAccountTooYoung
}

func githubMinimumAccountAgeCutoff(now time.Time) (time.Time, bool) {
	minimumAge := common.GitHubMinimumAccountAge
	if minimumAge <= 0 {
		return time.Time{}, false
	}
	switch common.NormalizeGitHubAccountAgeUnit(common.GitHubMinimumAccountAgeUnit) {
	case common.GitHubAccountAgeUnitYear:
		return now.AddDate(-minimumAge, 0, 0), true
	case common.GitHubAccountAgeUnitMonth:
		return now.AddDate(0, -minimumAge, 0), true
	default:
		return now.AddDate(0, 0, -minimumAge), true
	}
}

func isGitHubAccountOldEnough(createdAt time.Time, now time.Time) bool {
	cutoff, enabled := githubMinimumAccountAgeCutoff(now)
	if !enabled {
		return true
	}
	if createdAt.IsZero() {
		return false
	}
	return !createdAt.After(cutoff)
}

func githubMinimumAccountAgeUnitLabel(c *gin.Context) string {
	unit := common.NormalizeGitHubAccountAgeUnit(common.GitHubMinimumAccountAgeUnit)
	lang := i18n.GetLangFromContext(c)
	if lang == i18n.LangZhCN || lang == i18n.LangZhTW {
		switch unit {
		case common.GitHubAccountAgeUnitYear:
			return "年"
		case common.GitHubAccountAgeUnitMonth:
			return "个月"
		default:
			return "天"
		}
	}
	count := common.GitHubMinimumAccountAge
	switch unit {
	case common.GitHubAccountAgeUnitYear:
		if count == 1 {
			return "year"
		}
		return "years"
	case common.GitHubAccountAgeUnitMonth:
		if count == 1 {
			return "month"
		}
		return "months"
	default:
		if count == 1 {
			return "day"
		}
		return "days"
	}
}

func validateGitHubAccountAge(c *gin.Context, createdAt time.Time) *GitHubAccountAgeTooYoungError {
	if isGitHubAccountOldEnough(createdAt, time.Now().UTC()) {
		return nil
	}
	return &GitHubAccountAgeTooYoungError{
		Params: map[string]any{
			"Count": common.GitHubMinimumAccountAge,
			"Unit":  githubMinimumAccountAgeUnitLabel(c),
		},
	}
}

// pickOAuthUsername derives a meaningful, non-conflicting username from an OAuth login.
// It returns the login unchanged when it fits within UserNameMaxLength and is free;
// otherwise truncates to the max length and shortens one rune at a time on collision,
// down to minLen. It returns "" when no candidate is free, so the caller keeps the
// provider placeholder (e.g. "github_<id>").
func pickOAuthUsername(login string) string {
	const minLen = 3
	runes := []rune(login)
	start := len(runes)
	if start > model.UserNameMaxLength {
		start = model.UserNameMaxLength
	}
	for l := start; l >= minLen; l-- {
		candidate := string(runes[:l])
		exists, err := model.CheckUserExistOrDeleted(candidate, "")
		if err == nil && !exists {
			return candidate
		}
	}
	return ""
}

// HandleOAuth handles OAuth callback for all standard OAuth providers
func HandleOAuth(c *gin.Context) {
	providerName := c.Param("provider")
	provider := oauth.GetProvider(providerName)
	if provider == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgOAuthUnknownProvider),
		})
		return
	}

	session := sessions.Default(c)

	// 1. Validate state (CSRF protection)
	state := c.Query("state")
	expectedState, _ := session.Get("oauth_state").(string)
	if state == "" || expectedState == "" || state != expectedState {
		recordAuditEvent(c, model.AuditEvent{
			Category:   model.AuditCategoryAuth,
			Action:     "auth.oauth_blocked",
			Outcome:    model.AuditOutcomeBlocked,
			AuthMethod: "oauth:" + providerName,
			Summary:    "OAuth callback rejected: invalid state",
			Details:    model.EncodeAuditDetails(map[string]interface{}{"provider": providerName, "reason": "oauth_state_invalid"}),
		})
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"code":    "oauth_state_invalid",
			"message": i18n.T(c, i18n.MsgOAuthStateInvalid),
		})
		return
	}

	// 先做可用性与授权错误检查，再区分登录与绑定流程。
	// 2. Check if provider is enabled
	if !provider.IsEnabled() {
		apiLoginErrorI18n(c, "oauth_not_enabled", i18n.MsgOAuthNotEnabled, providerParams(provider.GetName()))
		return
	}

	// 3. Handle error from provider
	errorCode := c.Query("error")
	if errorCode != "" {
		errorDescription := c.Query("error_description")
		responseCode := "oauth_authorization_failed"
		if errorCode == "access_denied" {
			responseCode = "oauth_access_denied"
			errorDescription = i18n.T(c, i18n.MsgOAuthAccessDenied)
		} else if errorDescription == "" {
			errorDescription = i18n.T(c, i18n.MsgOAuthAuthorizationFailed)
		}
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"code":    responseCode,
			"message": errorDescription,
		})
		return
	}

	// 4. Check if user is already logged in (bind flow)
	if session.Get("username") != nil {
		session.Delete("oauth_state")
		_ = session.Save()
		handleOAuthBind(c, providerName, provider)
		return
	}

	// 登录流程在兑换授权码之前先做空 UA 拦截：不消耗 code、不读上游、不建账号。
	if blockLoginForMissingUserAgent(c, nil) {
		return
	}
	session.Delete("oauth_state")
	_ = session.Save()

	// 5. Exchange code for token
	code := c.Query("code")
	token, err := provider.ExchangeToken(c.Request.Context(), code, c)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	// 6. Get user info
	oauthUser, err := provider.GetUserInfo(c.Request.Context(), token)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	// 7. Find or create user
	user, err := findOrCreateOAuthUser(c, provider, oauthUser, session)
	if err != nil {
		var emailConflict *OAuthEmailAlreadyTakenError
		if errors.As(err, &emailConflict) && prepareOAuthOwnershipTransfer(c, providerName, provider, oauthUser, user, emailConflict, model.OAuthOwnershipTransferModeLogin) {
			return
		}
		switch e := err.(type) {
		case *OAuthUserDeletedError:
			apiLoginErrorI18n(c, "oauth_user_deleted", i18n.MsgOAuthUserDeleted)
		case *OAuthRegistrationDisabledError:
			apiLoginErrorI18n(c, "oauth_register_disabled", i18n.MsgUserOAuthRegisterDisabled)
		case *GitHubAccountAgeTooYoungError:
			apiLoginErrorI18n(c, "oauth_github_account_too_young", i18n.MsgOAuthGitHubAccountTooYoung, e.Params)
		case *OAuthEmailAlreadyTakenError, *oauth.OAuthError:
			handleOAuthError(c, err)
		default:
			common.ApiError(c, err)
		}
		return
	}

	// 8. Check user status
	if !refreshExpiredUserBan(c, user) {
		return
	}
	if user.Status != common.UserStatusEnabled {
		recordAuditEvent(c, model.AuditEvent{
			Category:       model.AuditCategoryAuth,
			Action:         "auth.oauth_blocked",
			Outcome:        model.AuditOutcomeBlocked,
			AuthMethod:     "oauth:" + providerName,
			TargetUserId:   user.Id,
			TargetUsername: user.Username,
			ResourceType:   "user",
			ResourceId:     strconv.Itoa(user.Id),
			Summary:        "OAuth login blocked: account disabled",
			Details:        model.EncodeAuditDetails(map[string]interface{}{"provider": providerName, "reason": model.LoginAuditReasonAccountDisabled}),
		})
		apiDisabledUser(c, user)
		return
	}

	// 9. Setup login
	setupLogin(user, c)
}

// handleOAuthBind handles binding OAuth account to existing user
func handleOAuthBind(c *gin.Context, providerKey string, provider oauth.Provider) {
	if !provider.IsEnabled() {
		apiLoginErrorI18n(c, "oauth_not_enabled", i18n.MsgOAuthNotEnabled, providerParams(provider.GetName()))
		return
	}
	userPtr, ok := resolveActiveSessionUser(c)
	if !ok {
		return
	}
	user := *userPtr

	// Exchange code for token
	code := c.Query("code")
	token, err := provider.ExchangeToken(c.Request.Context(), code, c)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	// Get user info
	oauthUser, err := provider.GetUserInfo(c.Request.Context(), token)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	// Check if this OAuth account is already bound (check both new ID and legacy ID)
	if provider.IsUserIDTaken(oauthUser.ProviderUserID) {
		apiLoginErrorI18n(c, "oauth_already_bound", i18n.MsgOAuthAlreadyBound, providerParams(provider.GetName()))
		return
	}
	// Also check legacy ID to prevent duplicate bindings during migration period
	if legacyID, ok := oauthUser.Extra["legacy_id"].(string); ok && legacyID != "" {
		if provider.IsUserIDTaken(legacyID) {
			apiLoginErrorI18n(c, "oauth_already_bound", i18n.MsgOAuthAlreadyBound, providerParams(provider.GetName()))
			return
		}
	}

	// Handle binding based on provider type
	if genericProvider, ok := provider.(*oauth.GenericOAuthProvider); ok {
		// Custom provider: use user_oauth_bindings table
		err = model.UpdateUserOAuthBinding(user.Id, genericProvider.GetProviderId(), oauthUser.ProviderUserID)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	} else {
		// Built-in provider: update user record directly
		provider.SetProviderUserID(&user, oauthUser.ProviderUserID)
		err = user.Update(false)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if err := fillOAuthEmailIfEmpty(provider, &user, oauthUser); err != nil {
		var emailConflict *OAuthEmailAlreadyTakenError
		if errors.As(err, &emailConflict) && prepareOAuthOwnershipTransfer(c, providerKey, provider, oauthUser, &user, emailConflict, model.OAuthOwnershipTransferModeBind) {
			return
		}
		handleOAuthError(c, err)
		return
	}
	recordUserSecurityAudit(c, user.Id, "user.oauth_bind", map[string]interface{}{
		"provider": providerKey,
	})

	common.ApiSuccessI18n(c, i18n.MsgOAuthBindSuccess, gin.H{
		"action": "bind",
	})
}

// findOrCreateOAuthUser finds existing user or creates new user
func findOrCreateOAuthUser(c *gin.Context, provider oauth.Provider, oauthUser *oauth.OAuthUser, session sessions.Session) (*model.User, error) {
	user := &model.User{}

	// Check if user already exists with new ID
	if provider.IsUserIDTaken(oauthUser.ProviderUserID) {
		err := provider.FillUserByProviderID(user, oauthUser.ProviderUserID)
		if err != nil {
			return nil, err
		}
		// Check if user has been deleted
		if user.Id == 0 {
			return nil, &OAuthUserDeletedError{}
		}
		if err := fillOAuthEmailIfEmpty(provider, user, oauthUser); err != nil {
			var emailConflict *OAuthEmailAlreadyTakenError
			if errors.As(err, &emailConflict) {
				return user, err
			}
			return nil, err
		}
		return user, nil
	}

	// Try to find user with legacy ID (for GitHub migration from login to numeric ID)
	if legacyID, ok := oauthUser.Extra["legacy_id"].(string); ok && legacyID != "" {
		if provider.IsUserIDTaken(legacyID) {
			err := provider.FillUserByProviderID(user, legacyID)
			if err != nil {
				return nil, err
			}
			if user.Id != 0 {
				// Found user with legacy ID, migrate to new ID
				common.SysLog(fmt.Sprintf("[OAuth] Migrating user %d from legacy_id=%s to new_id=%s",
					user.Id, legacyID, oauthUser.ProviderUserID))
				if err := user.UpdateGitHubId(oauthUser.ProviderUserID); err != nil {
					common.SysError(fmt.Sprintf("[OAuth] Failed to migrate user %d: %s", user.Id, err.Error()))
					// Continue with login even if migration fails
				}
				if err := fillOAuthEmailIfEmpty(provider, user, oauthUser); err != nil {
					var emailConflict *OAuthEmailAlreadyTakenError
					if errors.As(err, &emailConflict) {
						return user, err
					}
					return nil, err
				}
				return user, nil
			}
		}
	}

	// User doesn't exist, create new user if OAuth registration is enabled
	if !isOAuthRegistrationEnabled() {
		return nil, &OAuthRegistrationDisabledError{}
	}
	if _, ok := provider.(*oauth.GitHubProvider); ok {
		if err := validateGitHubAccountAge(c, oauthUser.CreatedAt); err != nil {
			return nil, err
		}
		if err := requireGitHubOAuthEmail(provider, oauthUser); err != nil {
			return nil, err
		}
	}

	// Set up new user
	user.Username = provider.GetProviderPrefix() + strconv.Itoa(model.GetMaxUserId()+1)

	if oauthUser.Username != "" {
		// Prefer the real login: use it directly when it fits and is free,
		// otherwise truncate to the max length and shorten one rune at a time
		// on collision. When nothing is free, keep the placeholder set above.
		if chosen := pickOAuthUsername(oauthUser.Username); chosen != "" {
			user.Username = chosen
		}
	}

	if oauthUser.DisplayName != "" {
		user.DisplayName = oauthUser.DisplayName
	} else if oauthUser.Username != "" {
		user.DisplayName = oauthUser.Username
	} else {
		user.DisplayName = provider.GetName() + " User"
	}
	var emailConflict *OAuthEmailAlreadyTakenError
	if oauthUser.Email != "" {
		user.Email = model.NormalizeEmail(oauthUser.Email)
		if err := model.EnsureEmailAvailable(user.Email, 0); err != nil {
			if errors.Is(err, model.ErrEmailAlreadyTaken) {
				emailConflict = newOAuthEmailAlreadyTakenError(provider, user.Email)
				user.Email = ""
			} else {
				return nil, err
			}
		}
	}
	user.Role = common.RoleCommonUser
	user.Status = common.UserStatusEnabled

	registrationCredential := getOAuthRegistrationCredential(c)
	var inviterId int

	// Use transaction to ensure user creation and OAuth binding are atomic
	if genericProvider, ok := provider.(*oauth.GenericOAuthProvider); ok {
		// Custom provider: create user and binding in a transaction
		err := model.DB.Transaction(func(tx *gorm.DB) error {
			// Create user
			resolvedInviterId, err := user.InsertWithRegistrationCredentialTx(
				tx,
				registrationCredential,
				common.RegisterInviteCodeRequired,
			)
			if err != nil {
				return err
			}
			inviterId = resolvedInviterId

			// Create OAuth binding
			binding := &model.UserOAuthBinding{
				UserId:         user.Id,
				ProviderId:     genericProvider.GetProviderId(),
				ProviderUserId: oauthUser.ProviderUserID,
			}
			if err := model.CreateUserOAuthBindingWithTx(tx, binding); err != nil {
				return err
			}

			return nil
		})
		if err != nil {
			return nil, err
		}

		// Perform post-transaction tasks (logs, sidebar config, inviter rewards)
		user.FinalizeOAuthUserCreation(inviterId)
	} else {
		// Built-in provider: create user and update provider ID in a transaction
		err := model.DB.Transaction(func(tx *gorm.DB) error {
			// Create user
			resolvedInviterId, err := user.InsertWithRegistrationCredentialTx(
				tx,
				registrationCredential,
				common.RegisterInviteCodeRequired,
			)
			if err != nil {
				return err
			}
			inviterId = resolvedInviterId

			// Set the provider user ID on the user model and update
			provider.SetProviderUserID(user, oauthUser.ProviderUserID)
			var nodeLocID any
			if user.NodeLocId != "" {
				nodeLocID = user.NodeLocId
			}
			if err := tx.Model(user).Updates(map[string]interface{}{
				"github_id":   user.GitHubId,
				"discord_id":  user.DiscordId,
				"oidc_id":     user.OidcId,
				"linux_do_id": user.LinuxDOId,
				"nodeloc_id":  nodeLocID,
				"wechat_id":   user.WeChatId,
				"telegram_id": user.TelegramId,
				"qq_id":       user.QQId,
				"steam_id":    user.SteamId,
			}).Error; err != nil {
				return err
			}

			return nil
		})
		if err != nil {
			return nil, err
		}

		// Perform post-transaction tasks
		user.FinalizeOAuthUserCreation(inviterId)
	}

	if emailConflict != nil {
		recordOAuthEmailConflict(provider, user, emailConflict.Email)
		return user, emailConflict
	}
	return user, nil
}

func fillOAuthEmailIfEmpty(provider oauth.Provider, user *model.User, oauthUser *oauth.OAuthUser) error {
	if user == nil || model.NormalizeEmail(user.Email) != "" {
		return nil
	}
	if err := requireGitHubOAuthEmail(provider, oauthUser); err != nil {
		return err
	}
	if oauthUser == nil || model.NormalizeEmail(oauthUser.Email) == "" {
		return nil
	}
	_, err := model.BindEmailToUserIfEmpty(user, oauthUser.Email)
	if errors.Is(err, model.ErrEmailAlreadyTaken) {
		email := model.NormalizeEmail(oauthUser.Email)
		recordOAuthEmailConflict(provider, user, email)
		return newOAuthEmailAlreadyTakenError(provider, email)
	}
	return err
}

func recordOAuthEmailConflict(provider oauth.Provider, user *model.User, email string) {
	if user == nil || user.Id <= 0 {
		return
	}
	providerName := "OAuth"
	if provider != nil && strings.TrimSpace(provider.GetName()) != "" {
		providerName = strings.TrimSpace(provider.GetName())
	}
	owners, ownerErr := model.GetUsersByNormalizedEmailUnscoped(email, user.Id)
	if ownerErr != nil {
		common.SysLog(fmt.Sprintf("[OAuth] failed to resolve email conflict owner: provider=%q oauth_user_id=%d oauth_username=%q email=%q error=%q", providerName, user.Id, user.Username, email, ownerErr.Error()))
		return
	}
	if len(owners) == 0 {
		common.SysLog(fmt.Sprintf("[OAuth] email conflict: provider=%q oauth_user_id=%d oauth_username=%q owner_user_id=unknown email=%q", providerName, user.Id, user.Username, email))
		return
	}
	_, isGitHub := provider.(*oauth.GitHubProvider)
	for _, owner := range owners {
		if isGitHub {
			if evidenceErr := model.UpsertGitHubEmailConflictEvidence(user.Id, owner.Id, email, common.GetTimestamp()); evidenceErr != nil {
				common.SysLog(fmt.Sprintf("[OAuth] failed to record GitHub email conflict evidence: oauth_user_id=%d owner_user_id=%d email=%q error=%q", user.Id, owner.Id, email, evidenceErr.Error()))
			}
		}
		common.SysLog(fmt.Sprintf("[OAuth] email conflict: provider=%q oauth_user_id=%d oauth_username=%q owner_user_id=%d owner_username=%q email=%q", providerName, user.Id, user.Username, owner.Id, owner.Username, email))
	}
}

func requireGitHubOAuthEmail(provider oauth.Provider, oauthUser *oauth.OAuthUser) error {
	if _, ok := provider.(*oauth.GitHubProvider); !ok {
		return nil
	}
	if oauthUser == nil || model.NormalizeEmail(oauthUser.Email) == "" {
		return oauth.NewOAuthError(i18n.MsgOAuthUserInfoEmpty, providerParams(provider.GetName()))
	}
	return nil
}

// Error types for OAuth
type OAuthUserDeletedError struct{}

func (e *OAuthUserDeletedError) Error() string {
	return "user has been deleted"
}

type OAuthRegistrationDisabledError struct{}

func (e *OAuthRegistrationDisabledError) Error() string {
	return "registration is disabled"
}

type OAuthEmailAlreadyTakenError struct {
	Provider               string
	Email                  string
	OpportunityUnavailable bool
}

func (e *OAuthEmailAlreadyTakenError) Error() string {
	return "email is already in use"
}

func newOAuthEmailAlreadyTakenError(provider oauth.Provider, email string) *OAuthEmailAlreadyTakenError {
	providerName := "OAuth"
	if provider != nil && strings.TrimSpace(provider.GetName()) != "" {
		providerName = strings.TrimSpace(provider.GetName())
	}
	return &OAuthEmailAlreadyTakenError{
		Provider: providerName,
		Email:    model.NormalizeEmail(email),
	}
}

// handleOAuthError handles OAuth errors and returns translated message
func handleOAuthError(c *gin.Context, err error) {
	if handleRegistrationCredentialError(c, err) {
		return
	}
	switch e := err.(type) {
	case *oauth.OAuthError:
		if e.Params != nil {
			common.ApiErrorI18n(c, e.MsgKey, e.Params)
		} else {
			common.ApiErrorI18n(c, e.MsgKey)
		}
	case *oauth.AccessDeniedError:
		common.ApiErrorMsg(c, e.Message)
	case *oauth.TrustLevelError:
		apiLoginErrorI18n(c, "oauth_trust_level_low", i18n.MsgOAuthTrustLevelLow)
	case *OAuthEmailAlreadyTakenError:
		if e.OpportunityUnavailable {
			apiLoginErrorI18n(c, "oauth_ownership_transfer_unavailable", i18n.MsgOAuthOwnershipTransferUnavailable, providerParams(e.Provider))
		} else {
			apiLoginErrorI18n(c, "oauth_email_already_bound", i18n.MsgOAuthEmailAlreadyBound, providerParams(e.Provider))
		}
	default:
		common.ApiError(c, err)
	}
}
