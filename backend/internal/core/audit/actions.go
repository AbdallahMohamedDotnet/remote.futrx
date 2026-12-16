package audit

// Action names are dot-separated and hierarchical so the read API can filter
// by prefix: "project." matches every project action, "project.secret."
// matches only the secret ones. Keep the segments stable — operators build
// queries and alerts against these strings.
const (
	ActionAuthLoginSuccess = "auth.login.success"
	ActionAuthLoginFailure = "auth.login.failure"
	ActionAuthLogout       = "auth.logout"
	ActionAuthAdminClaim   = "auth.admin.claim"

	ActionUserInvite     = "user.invite"
	ActionUserRemove     = "user.remove"
	ActionUserRoleChange = "user.role-change"

	ActionProjectCreate       = "project.create"
	ActionProjectRename       = "project.rename"
	ActionProjectDelete       = "project.delete"
	ActionProjectMemberAdd    = "project.member.add"
	ActionProjectMemberRemove = "project.member.remove"

	ActionProjectSecretRead   = "project.secret.read"
	ActionProjectSecretSet    = "project.secret.set"
	ActionProjectSecretDelete = "project.secret.delete"

	ActionProjectContainerStart   = "project.container.start"
	ActionProjectContainerStop    = "project.container.stop"
	ActionProjectContainerRestart = "project.container.restart"
	ActionProjectContainerRecycle = "project.container.recycle"
	ActionProjectContainerRepair  = "project.container.repair-network"
	ActionProjectContainerLimits  = "project.container.limits"

	ActionChatCreate = "chat.create"
	ActionChatDelete = "chat.delete"

	ActionAgentRunStart    = "agent.run.start"
	ActionAgentRunCancel   = "agent.run.cancel"
	ActionAgentRunComplete = "agent.run.complete"
	ActionAgentAccountUse  = "agent.account.use"
	ActionPromptSubmit     = "prompt.submit"

	ActionScheduleCreate = "schedule.create"
	ActionScheduleUpdate = "schedule.update"
	ActionScheduleArm    = "schedule.arm"
	ActionScheduleDelete = "schedule.delete"
	ActionScheduleRunNow = "schedule.run-now"

	ActionSettingsGoogleOAuth     = "settings.google-oauth.configure"
	ActionSettingsAgentConnect    = "settings.agent.connect"
	ActionSettingsAgentDisconnect = "settings.agent.disconnect"

	ActionSelfUpdateTrigger = "self-update.trigger"

	ActionWorkspaceFileUpload      = "workspace.file.upload"
	ActionWorkspaceFileDownload    = "workspace.file.download"
	ActionWorkspaceArchiveDownload = "workspace.file.archive-download"
	ActionWorkspaceGitCheckout     = "workspace.git.checkout"
	ActionWorkspaceIDEOpen         = "workspace.ide.open"
	ActionWorkspaceTerminalOpen    = "workspace.terminal.open"
	ActionWorkspaceTerminalClose   = "workspace.terminal.close"

	ActionApplicationPermissionsReplaced = "application.permissions.replaced"
	ActionWorkspaceApplicationOpen       = "workspace.application.open"
	ActionApplicationOpen                = "application.open"
	ActionApplicationBackendDenied       = "application.backend.denied"

	ActionDaytonaConnectionView    = "daytona.connection.view"
	ActionDaytonaConnectionUpdate  = "daytona.connection.update"
	ActionDaytonaConnectionDelete  = "daytona.connection.delete"
	ActionDaytonaConnectionTest    = "daytona.connection.test"
	ActionDaytonaLimitsView        = "daytona.limits.view"
	ActionDaytonaLimitsUpdate      = "daytona.limits.update"
	ActionDaytonaModelKeyUpdate    = "daytona.model_key.update"
	ActionDaytonaModelKeyDelete    = "daytona.model_key.delete"
	ActionDaytonaSSHHostKeyConfirm = "daytona.ssh_host_key.confirm"
	ActionDaytonaSandboxCreate     = "daytona.sandbox.create"
	ActionDaytonaSandboxStart      = "daytona.sandbox.start"
	ActionDaytonaSandboxStop       = "daytona.sandbox.stop"
	ActionDaytonaSandboxPause      = "daytona.sandbox.pause"
	ActionDaytonaSandboxResume     = "daytona.sandbox.resume"
	ActionDaytonaSandboxDelete     = "daytona.sandbox.delete"
	ActionDaytonaSandboxView       = "daytona.sandbox.view"
	ActionDaytonaSandboxesList     = "daytona.sandboxes.list"
	ActionDaytonaImagesList        = "daytona.images.list"
	ActionDaytonaUsageView         = "daytona.usage.view"
)

// Target types recorded alongside an action.
const (
	TargetProject     = "project"
	TargetUser        = "user"
	TargetSecret      = "secret"
	TargetChat        = "chat"
	TargetSchedule    = "schedule"
	TargetAgent       = "agent"
	TargetFile        = "file"
	TargetSession     = "session"
	TargetServer      = "server"
	TargetApplication = "application"

	TargetDaytonaConnection = "daytona-connection"
	TargetDaytonaSandbox    = "daytona-sandbox"
	TargetDaytonaModelKey   = "daytona-model-key"
	TargetDaytonaHostKey    = "daytona-ssh-host-key"
)
