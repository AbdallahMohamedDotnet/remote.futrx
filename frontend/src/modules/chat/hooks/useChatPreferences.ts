import type {
  ChatMeta,
  ApprovalPolicy,
  ChatMode,
  ChatProvider,
  ReasoningEffort,
  SelectedSkill,
  ServiceTier,
  SandboxPolicy,
} from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { useUserSettingsContext } from "@/modules/settings/hooks/useUserSettingsContext.ts";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState.ts";
import { useRunLocation } from "@/modules/chat/hooks/useRunLocation.ts";
import { useChatMetaActions } from "@/modules/chat/hooks/useChatMetaActions.ts";

export function useChatPreferences({
  chat,
  loadedMeta,
  refreshMeta,
}: {
  chat: ChatMeta;
  loadedMeta: ChatMeta | null;
  refreshMeta: () => Promise<void>;
}) {
  const { settings, setChatSettings } = useUserSettingsContext();
  const preferenceScope = chat.projectId ? "project" : "host";
  const defaults =
    preferenceScope === "project" ? settings.projectChat : settings.chat;
  const displayMeta = chatPreferenceState.resolveMeta(
    chat,
    loadedMeta,
    defaults,
  );
  const displayProvider = displayMeta.provider;
  const displayModel = displayMeta.model;
  const displayMode = displayMeta.mode;
  const selectedSkills = displayMeta.selectedSkills || [];
  const loadedSkills = chatPreferenceState.loadedFor(
    displayMeta.loadedSkills || [],
    displayProvider,
  );
  const metaActions = useChatMetaActions({ chatId: chat.id, refreshMeta });
  const runLocation = useRunLocation(displayMeta);
  // A chat in Daytona is its own: nothing changed in it becomes the default
  // for new chats, and the sign-in the defaults remember is left alone.
  const remember = (patch: Parameters<typeof setChatSettings>[1]) => {
    if (runLocation.rememberChoices)
      void setChatSettings(preferenceScope, patch);
  };

  function changeAgent(
    provider: ChatProvider,
    accountId: string,
    model: string,
  ) {
    if (!runLocation.agentSwitching) {
      // It runs on one shared key: only the model can change, and the
      // provider and account are never sent.
      if (model === displayModel) return;
      metaActions.applyMeta({ model, reasoningEffort: "", serviceTier: "" });
      return;
    }
    if (
      provider === displayProvider &&
      accountId === displayMeta.accountId &&
      model === displayModel
    )
      return;
    const providerChanged = provider !== displayProvider;
    const agentChanged = providerChanged || model !== displayModel;
    metaActions.applyMeta({
      provider,
      accountId,
      model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
      ...(providerChanged ? { selectedSkills: [] } : {}),
    });
    remember({
      provider,
      accountId,
      model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
    });
  }

  function selectSkill(skill: RegisteredSkill) {
    const next = chatPreferenceState.selectedSkill(skill, displayProvider);
    if (
      chatPreferenceState.includesSkill(
        selectedSkills,
        next,
        displayProvider,
      ) ||
      chatPreferenceState.isLoaded(loadedSkills, next, displayProvider)
    )
      return;
    metaActions.applyMeta({ selectedSkills: [...selectedSkills, next] });
  }

  function removeSelectedSkill(skill: SelectedSkill) {
    metaActions.applyMeta({
      selectedSkills: chatPreferenceState.withoutSkill(
        selectedSkills,
        skill,
        displayProvider,
      ),
    });
  }

  function changeMode(
    mode: ChatMode,
    modelPreset?: string,
    reasoningPreset?: string,
  ) {
    const patch = {
      mode,
      ...(modelPreset ? { model: modelPreset } : {}),
      ...(reasoningPreset ? { reasoningEffort: reasoningPreset } : {}),
    };
    metaActions.applyMeta(patch);
    remember(patch);
  }

  function changeReasoningEffort(reasoningEffort: ReasoningEffort) {
    metaActions.applyMeta({ reasoningEffort });
    remember({ reasoningEffort });
  }

  function changeServiceTier(serviceTier: ServiceTier) {
    metaActions.applyMeta({ serviceTier });
    remember({ serviceTier });
  }

  function changeApprovalPolicy(approvalPolicy: ApprovalPolicy) {
    metaActions.applyMeta({ approvalPolicy });
    remember({ approvalPolicy });
  }

  function changeSandboxPolicy(sandboxPolicy: SandboxPolicy) {
    metaActions.applyMeta({ sandboxPolicy });
    remember({ sandboxPolicy });
  }

  return {
    displayMeta,
    displayMode,
    selectedSkills,
    loadedSkills,
    changeAgent,
    changeMode,
    changeReasoningEffort,
    changeServiceTier,
    changeApprovalPolicy,
    changeSandboxPolicy,
    selectSkill,
    removeSelectedSkill,
  };
}
