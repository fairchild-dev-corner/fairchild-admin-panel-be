package core

import (
	"database/sql"
	"fmt"
	"log"

	account_handler "fairchild-admin-panel-be/internal/handlers/account"
	applications_handler "fairchild-admin-panel-be/internal/handlers/applications"
	audit_handler "fairchild-admin-panel-be/internal/handlers/audit"
	auth_handler "fairchild-admin-panel-be/internal/handlers/auth"
	blasts_handler "fairchild-admin-panel-be/internal/handlers/blasts"
	capabilities_handler "fairchild-admin-panel-be/internal/handlers/capabilities"
	claims_handler "fairchild-admin-panel-be/internal/handlers/claims"
	contact_handler "fairchild-admin-panel-be/internal/handlers/contact"
	dashboard_handler "fairchild-admin-panel-be/internal/handlers/dashboard"
	giftchecks_handler "fairchild-admin-panel-be/internal/handlers/giftchecks"
	health_handler "fairchild-admin-panel-be/internal/handlers/health"
	locks_handler "fairchild-admin-panel-be/internal/handlers/locks"
	members_handler "fairchild-admin-panel-be/internal/handlers/members"
	metrics_handler "fairchild-admin-panel-be/internal/handlers/metrics"
	portal_handler "fairchild-admin-panel-be/internal/handlers/portal"
	site_handler "fairchild-admin-panel-be/internal/handlers/site"
	users_handler "fairchild-admin-panel-be/internal/handlers/users"
	voters_handler "fairchild-admin-panel-be/internal/handlers/voters"
	middlewares "fairchild-admin-panel-be/internal/middlewares"
	models "fairchild-admin-panel-be/internal/models/config"
	account_repo "fairchild-admin-panel-be/internal/repositories/account"
	applications_repo "fairchild-admin-panel-be/internal/repositories/applications"
	audit_repo "fairchild-admin-panel-be/internal/repositories/audit"
	auth_repo "fairchild-admin-panel-be/internal/repositories/auth"
	blasts_repo "fairchild-admin-panel-be/internal/repositories/blasts"
	capabilities_repo "fairchild-admin-panel-be/internal/repositories/capabilities"
	claims_repo "fairchild-admin-panel-be/internal/repositories/claims"
	contact_repo "fairchild-admin-panel-be/internal/repositories/contact"
	dashboard_repo "fairchild-admin-panel-be/internal/repositories/dashboard"
	giftchecks_repo "fairchild-admin-panel-be/internal/repositories/giftchecks"
	locks_repo "fairchild-admin-panel-be/internal/repositories/locks"
	members_repo "fairchild-admin-panel-be/internal/repositories/members"
	metrics_repo "fairchild-admin-panel-be/internal/repositories/metrics"
	portal_repo "fairchild-admin-panel-be/internal/repositories/portal"
	site_repo "fairchild-admin-panel-be/internal/repositories/site"
	users_repo "fairchild-admin-panel-be/internal/repositories/users"
	voters_repo "fairchild-admin-panel-be/internal/repositories/voters"
	router "fairchild-admin-panel-be/internal/routes"
	account_service "fairchild-admin-panel-be/internal/services/account"
	applications_service "fairchild-admin-panel-be/internal/services/applications"
	audit_service "fairchild-admin-panel-be/internal/services/audit"
	auth_service "fairchild-admin-panel-be/internal/services/auth"
	blasts_service "fairchild-admin-panel-be/internal/services/blasts"
	capabilities_service "fairchild-admin-panel-be/internal/services/capabilities"
	claims_service "fairchild-admin-panel-be/internal/services/claims"
	composer_service "fairchild-admin-panel-be/internal/services/composer"
	contact_service "fairchild-admin-panel-be/internal/services/contact"
	dashboard_service "fairchild-admin-panel-be/internal/services/dashboard"
	giftchecks_service "fairchild-admin-panel-be/internal/services/giftchecks"
	health_service "fairchild-admin-panel-be/internal/services/health"
	locks_service "fairchild-admin-panel-be/internal/services/locks"
	members_service "fairchild-admin-panel-be/internal/services/members"
	"fairchild-admin-panel-be/internal/services/messaging"
	metrics_service "fairchild-admin-panel-be/internal/services/metrics"
	portal_service "fairchild-admin-panel-be/internal/services/portal"
	site_service "fairchild-admin-panel-be/internal/services/site"
	users_service "fairchild-admin-panel-be/internal/services/users"
	voters_service "fairchild-admin-panel-be/internal/services/voters"
	"fairchild-admin-panel-be/pkg/database"

	"github.com/gin-gonic/gin"
)

type APIServer struct {
	server        *gin.Engine
	hostConf      *models.HostConfig
	mysqlDB       *sql.DB
	branchDBs     database.BranchDBs
	jwtConf       *models.JWTConfig
	healthTargets []models.HealthCheckTarget
	messagingConf *models.MessagingConfig
}

func NewAPIServer(
	s *gin.Engine,
	h *models.HostConfig,
	mysqlDB *sql.DB,
	branchDBs database.BranchDBs,
	jwtConf *models.JWTConfig,
	healthTargets []models.HealthCheckTarget,
	messagingConf *models.MessagingConfig,
) *APIServer {
	return &APIServer{
		server:        s,
		hostConf:      h,
		mysqlDB:       mysqlDB,
		branchDBs:     branchDBs,
		jwtConf:       jwtConf,
		healthTargets: healthTargets,
		messagingConf: messagingConf,
	}
}

func (s *APIServer) Run() {

	// Define Routes Config
	routes := router.NewRouterConfig(s.server, s.hostConf.AllowedOrigins)
	routes.InitConfig()
	api := routes.RoutesGroup()

	// auth: repo -> service -> handler (username + password, no OTP)
	authRepo := auth_repo.NewAuthRepository(s.mysqlDB)
	tokenService := auth_service.NewTokenService(s.jwtConf)
	authService, err := auth_service.NewAuthService(authRepo, tokenService)
	if err != nil {
		log.Fatalf("unable to init auth service: %v", err)
	}
	authHandler := auth_handler.NewHandler(authService, s.hostConf.BuildEnv)
	authHandler.RegisterRoutes(api)

	// capabilities: what each manager, supervisor and staff account may see
	// and do, set by super admins and admins (cached; read by
	// RequireCapability on every guarded route)
	usersRepo := users_repo.NewUsersRepository(s.mysqlDB)
	capabilitiesRepo := capabilities_repo.NewCapabilitiesRepository(s.mysqlDB)
	capabilitiesService := capabilities_service.NewCapabilitiesService(capabilitiesRepo, usersRepo)

	// admin: every route below sits behind RequirePanelAuth, which accepts
	// only active users_panel accounts. Routes then add
	// middlewares.RequireCapability (super admins and admins pass; others per
	// their account's capabilities) or middlewares.RequireAdmin() for the
	// Users and Capabilities pages.
	admin := api.Group("/admin", middlewares.RequirePanelAuth(authService), middlewares.WithCapabilities(capabilitiesService.Allows))
	capabilities_handler.NewHandler(capabilitiesService).RegisterRoutes(admin)

	// dashboard: repo -> service -> handler
	dashboardRepo := dashboard_repo.NewDashboardRepository(s.mysqlDB, s.branchDBs)
	dashboardService := dashboard_service.NewDashboardService(dashboardRepo)
	dashboard_handler.NewHandler(dashboardService).RegisterRoutes(admin)

	// members: repos -> service -> handler (admin_members CRUD + read-only
	// branch ledger members)
	membersRepo := members_repo.NewMembersRepository(s.mysqlDB)
	ledgerMembersRepo := members_repo.NewLedgerMembersRepository(s.branchDBs)
	membersService := members_service.NewMembersService(membersRepo, ledgerMembersRepo)
	members_handler.NewHandler(membersService).RegisterRoutes(admin)

	// portal: repo -> service -> handler (fairchild_be `users`: list, contact
	// update, remove; ledger details looked up per page)
	portalRepo := portal_repo.NewPortalRepository(s.mysqlDB)
	portalService := portal_service.NewPortalService(portalRepo, ledgerMembersRepo)
	portal_handler.NewHandler(portalService).RegisterRoutes(admin)

	// Email (SMTP) and text (Movider) for messages to members; nil when that
	// provider isn't configured.
	var emailSender messaging.EmailSender
	var smsSender messaging.SMSSender
	if s.messagingConf.SMTP != nil {
		emailSender = messaging.NewSMTPClient(s.messagingConf.SMTP)
	}
	if s.messagingConf.Movider != nil {
		smsSender = messaging.NewMoviderClient(s.messagingConf.Movider)
	}

	// applications: repo -> service -> handler (loan + membership reviews,
	// and texting or emailing a loan applicant)
	applicationsRepo := applications_repo.NewApplicationsRepository(s.mysqlDB)
	applicationsService := applications_service.NewApplicationsService(applicationsRepo, emailSender, smsSender)
	applications_handler.NewHandler(applicationsService).RegisterRoutes(admin)

	// account claims: repo -> service -> handler (fairchild_be
	// `account_claim_requests`: list, approve = copy the requested
	// email/mobile onto the matching portal account + tell the member by
	// email and text, reject)
	claimsRepo := claims_repo.NewClaimsRepository(s.mysqlDB)
	claimsService := claims_service.NewClaimsService(claimsRepo, emailSender, smsSender).
		WithPhotos(claims_service.NewBlobPhotos(s.messagingConf.BlobToken))
	claims_handler.NewHandler(claimsService).RegisterRoutes(admin)

	// locked accounts: repo -> service -> handler (fairchild_be
	// `locked_member_accounts`: list locked/unlocked, unlock + tell the
	// member by email and text)
	locksRepo := locks_repo.NewLocksRepository(s.mysqlDB)
	locksService := locks_service.NewLocksService(locksRepo, emailSender, smsSender)
	locks_handler.NewHandler(locksService).RegisterRoutes(admin)

	// contact messages: repo -> service -> handler (fairchild_be
	// `contact_messages`, read only; replies by email (SMTP) or text
	// (Movider), recorded in `contact_message_replies`)
	contactRepo := contact_repo.NewContactRepository(s.mysqlDB)
	contactService := contact_service.NewContactService(contactRepo, emailSender, smsSender)
	contact_handler.NewHandler(contactService).RegisterRoutes(admin)

	// SMS/email blasts: repo -> service -> handler (`message_blasts` +
	// `message_blast_recipients`; audience from fairchild_be `users`, branch
	// via the portal ledger index; a background worker sends them)
	blastsRepo := blasts_repo.NewBlastsRepository(s.mysqlDB)
	blastsService := blasts_service.NewBlastsService(blastsRepo, portalService, emailSender, smsSender, s.messagingConf.Blast)
	// FYRO AI Composer: drafts blasts with OpenAI GPT-4o mini (off without OPENAI_API_KEY)
	var composerService *composer_service.ComposerService
	if c := s.messagingConf.Composer; c != nil {
		composerService = composer_service.NewComposerService(c.APIKey, c.Model)
	}
	blasts_handler.NewHandler(blastsService, composerService).RegisterRoutes(admin)

	// voters: repo -> service -> handler (`voter_master_list`, uploaded from
	// Excel; Members List = fairchild_be `users` joined with it)
	votersRepo := voters_repo.NewVotersRepository(s.mysqlDB)
	votersService := voters_service.NewVotersService(votersRepo, authService, portalService)
	voters_handler.NewHandler(votersService).RegisterRoutes(admin)

	// gift checks: repo -> service -> handler (`gift_check_claims`; members =
	// the old portal's `member_qr_code` joined with fairchild_be `users`;
	// regular/associate type from the portal ledger index)
	giftChecksRepo := giftchecks_repo.NewGiftChecksRepository(s.mysqlDB)
	giftChecksService := giftchecks_service.NewGiftChecksService(giftChecksRepo, portalService, ledgerMembersRepo, authService)
	giftchecks_handler.NewHandler(giftChecksService).RegisterRoutes(admin)

	// site: repo -> service -> handler (maintenance mode, admin + public)
	siteRepo := site_repo.NewSiteRepository(s.mysqlDB)
	siteService := site_service.NewSiteService(siteRepo)
	siteHandler := site_handler.NewHandler(siteService)
	siteHandler.RegisterRoutes(admin)
	siteHandler.RegisterPublicRoutes(api)

	// health: service -> handler (pings DBs and HEALTH_CHECK_URLS)
	healthService := health_service.NewHealthService(s.mysqlDB, s.branchDBs, s.healthTargets)
	healthHandler := health_handler.NewHandler(healthService)
	healthHandler.RegisterRoutes(admin)
	healthHandler.RegisterPublicRoutes(api)

	// metrics: repo -> service -> handler
	metricsRepo := metrics_repo.NewMetricsRepository(s.mysqlDB)
	metricsService := metrics_service.NewMetricsService(metricsRepo)
	metrics_handler.NewHandler(metricsService).RegisterRoutes(admin)

	// audit: repo -> service -> handler (writes happen inside each mutation)
	auditRepo := audit_repo.NewAuditRepository(s.mysqlDB)
	auditService := audit_service.NewAuditService(auditRepo)
	audit_handler.NewHandler(auditService).RegisterRoutes(admin)

	// account: repo -> service -> handler (the signed-in panel user's own
	// profile, sessions, sign-ins and actions; read only)
	accountRepo := account_repo.NewAccountRepository(s.mysqlDB)
	accountService := account_service.NewAccountService(accountRepo, authService)
	account_handler.NewHandler(accountService).RegisterRoutes(admin)

	// users: service -> handler (every users_panel account; super admins and
	// admins add accounts and change the role or status of those below them)
	users_handler.NewHandler(users_service.NewUsersService(usersRepo)).RegisterRoutes(admin)

	addr := fmt.Sprintf(":%s", s.hostConf.Port)
	if err := s.server.Run(addr); err != nil {
		log.Fatalf("unable to serve: %v", err)
	}
}
