function createMiniswarApp() {
  let gameEventSource = null;
  return {
    game: null,
    timeline: [],
    legalActions: [],
    legalActionDetails: [],
    selectedUnit: "",
    selectedMini: "",
    messages: [],
    placementPreview: null,
    setupSidebarCollapsed: false,
    sidebarSections: { details: true, feedback: true, history: true },
    newGameConfigOpen: false,
    remoteJoinKeysOpen: false,
    remoteJoinKeys: [],
    remoteJoinKeyCopyStatus: {},
    playerAccessTokens: {},
    gameAccessRequired: false,
    joinGameOpen: false,
    joinCredential: "",
    joinRedemptionKey: "",
    joinRedemptionJoinKey: "",
    joinGameLoading: false,
    joinGameError: "",
    displayMode: "landing",
    gameReadOnly: false,
    currentStep: 0,
    viewStep: 0,
    preserveStepURL: false,
    forkOriginView: false,
    timelineStateVersion: 0,
    historyStepLoading: false,
    forkLoading: false,
    assignedPlayerId: null,
    assignedPlayerGameId: "",
    navigationGeneration: 0,
    gameEventGameId: "",
    gameEventGeneration: 0,
    gameEventRefreshPending: false,
    gameEventTargetVersion: 0,
    gameEventForkPending: false,
    savedGames: [],
    savedGamesLoading: false,
    savedGamesError: "",
    gamesSortKey: "createdAt",
    gamesSortDirection: "desc",
    armies: [],
    battlemaps: [],
    editorBattlemap: null,
    battlemapJSONBusy: "",
    battlemapSelectionGeneration: 0,
    selectedTerrainId: "",
    armyDefaultsApplied: false,
    camera: { x: 0, y: 0, width: 760, height: 520 },
    cameraMapId: "",
    activeCommand: null,
    setup: {
      battlemapId: "old_road",
      player1ArmyId: "",
      player2ArmyId: "",
      player1Control: "human",
      player2Control: "human",
      player1: { base: "25x25", count: 12, units: [{ base: "25x25", count: 12 }] },
      player2: { base: "25x25", count: 10, units: [{ base: "25x25", count: 10 }] },
    },
    move: { direction: "forward", distanceMm: 100 },
    pivot: { facingDeg: 0 },
    discorporate: { x: 0, y: 0 },

    isSetupPhase() {
      return this.game?.phase === "setup";
    },

    toggleSetupSidebar() {
      this.setupSidebarCollapsed = !this.setupSidebarCollapsed;
    },

    toggleSidebarSection(section) {
      if (!Object.prototype.hasOwnProperty.call(this.sidebarSections, section)) return;
      this.sidebarSections[section] = !this.sidebarSections[section];
    },

    async initGame() {
      await Promise.all([this.loadBattlemaps(), this.loadArmies({ defaultSelections: true })]);
      const loadedFromURL = await this.loadGameFromLocation();
      if (loadedFromURL) return;
      this.ensureCameraForCurrentMap();
    },

    async initBattlemapsPage() {
      this.displayMode = "battlemaps";
      await this.loadBattlemaps();
      const first = this.battlemaps.find((battlemap) => battlemap.id === this.setup.battlemapId) || this.battlemaps[0];
      if (first) this.selectBattlemapForEdit(first.id);
      else this.newBattlemap();
    },

    async initGamesPage() {
      this.displayMode = "games";
      this.savedGamesLoading = true;
      this.savedGamesError = "";
      this.savedGames = [];
      try {
        const response = await this.api("/api/games");
        if (response.ok) {
          this.savedGames = response.games || [];
        } else {
          const details = [...(response.errors || []), ...(response.messages || [])].filter(Boolean).join(" ");
          this.savedGamesError = details || "The saved-games request failed. Try again.";
        }
      } catch {
        this.savedGamesError = "The saved-games request failed. Check your connection and try again.";
      } finally {
        this.savedGamesLoading = false;
      }
    },

    showLanding() {
      return this.displayMode === "landing";
    },

    openJoinGame() {
      this.joinGameError = "";
      const pendingJoin = this.pendingJoin();
      if (pendingJoin) {
        this.joinCredential = pendingJoin.joinKey;
        this.joinRedemptionKey = pendingJoin.redemptionKey;
        this.joinRedemptionJoinKey = pendingJoin.joinKey;
      }
      this.joinGameOpen = true;
      this.$nextTick(() => this.$refs.joinGameCredential?.focus());
    },

    closeJoinGame() {
      if (!this.joinGameOpen || this.joinGameLoading) return;
      this.joinGameOpen = false;
      this.joinCredential = "";
      this.joinRedemptionKey = "";
      this.joinRedemptionJoinKey = "";
      this.joinGameError = "";
      this.$nextTick(() => this.$refs.joinGameTrigger?.focus());
    },

    async submitJoinGame() {
      if (this.joinGameLoading) return;
      const credential = this.joinCredential.trim();
      const isJoinKey = credential.startsWith("join_");
      const isAccessToken = credential.startsWith("mws_");
      if (!isJoinKey && !isAccessToken) {
        this.joinGameError = "Enter a join key beginning with join_ or an access token beginning with mws_.";
        return;
      }

      this.joinGameLoading = true;
      this.joinGameError = "";
      try {
        if (isJoinKey && (this.joinRedemptionJoinKey !== credential || !this.joinRedemptionKey)) {
          const pendingJoin = this.pendingJoin(credential);
          const bytes = new Uint8Array(32);
          if (pendingJoin?.joinKey === credential) this.joinRedemptionKey = pendingJoin.redemptionKey;
          else {
            crypto.getRandomValues(bytes);
            this.joinRedemptionKey = `redeem_${Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("")}`;
          }
          this.joinRedemptionJoinKey = credential;
        }
        if (isJoinKey && !this.persistPendingJoin(credential, this.joinRedemptionKey)) {
          this.joinGameError = "Unable to save join recovery credentials in this browser. Enable session storage and try again.";
          return;
        }
        const response = isAccessToken
          ? await this.api("/api/games/session", {
              headers: { Authorization: `Bearer ${credential}` },
            })
          : await this.api("/api/games/join", {
              method: "POST",
              body: JSON.stringify({ joinKey: credential, redemptionKey: this.joinRedemptionKey }),
            });
        if (!response.ok) {
          this.joinGameError =
            [...(response.errors || []), ...(response.messages || [])][0] ||
            "Unable to join game. Check the credential and try again.";
          return;
        }

        const token = isAccessToken ? credential : response.accessToken;
        if (!response.game?.id || response.playerId === undefined || response.playerId === null || !token) {
          this.joinGameError = "The server returned an incomplete game session. Request a new credential and try again.";
          return;
        }
        const tokenPersisted = this.persistPlayerAccessToken(response.game.id, response.playerId, token);
        if (isJoinKey && tokenPersisted) this.clearPendingJoin(credential);
        this.enterGameDisplay();
        await this.setGameFromResponse(response, {
          resetSelection: true,
          readOnly: false,
          allowGameChange: true,
          preserveStepURL: false,
        });
        this.messages = [...(response.messages || []), ...(response.errors || [])];
        this.joinGameOpen = false;
        this.joinCredential = "";
        if (!isJoinKey || tokenPersisted) {
          this.joinRedemptionKey = "";
          this.joinRedemptionJoinKey = "";
        }
        this.joinGameError = "";
      } catch {
        this.joinGameError = "Unable to join game. Check your connection and try again.";
      } finally {
        this.joinGameLoading = false;
      }
    },

    enterGameDisplay() {
      this.displayMode = "game";
    },

    gameNavigationContext() {
      return this.navigationGeneration;
    },

    gameNavigationIsCurrent(context) {
      return context === this.navigationGeneration;
    },

    closeGameEvents() {
      this.gameEventGeneration += 1;
      gameEventSource?.close();
      gameEventSource = null;
      this.gameEventGameId = "";
      this.gameEventRefreshPending = false;
      this.gameEventTargetVersion = 0;
      this.gameEventForkPending = false;
    },

    async waitForGameEventRetry(delay, generation) {
      await new Promise((resolve) => setTimeout(resolve, delay));
      return generation === this.gameEventGeneration;
    },

    async gameRefreshResponse(gameId) {
      if (this.forkOriginView) {
        return this.api(`/api/games/${encodeURIComponent(gameId)}/fork-origin`);
      }
      if (!this.preserveStepURL) {
        return this.api(`/api/games/${encodeURIComponent(gameId)}`);
      }
      let response = await this.api(`/api/games/${encodeURIComponent(gameId)}/steps/${this.viewStep}`);
      if (response?.ok) return response;
      const baseline = await this.api(`/api/games/${encodeURIComponent(gameId)}/steps/0`);
      if (!baseline?.ok) return response;
      const currentStep = Number(baseline.currentStep);
      if (!Number.isInteger(currentStep) || currentStep <= 0) return baseline;
      response = await this.api(`/api/games/${encodeURIComponent(gameId)}/steps/${currentStep}`);
      return response;
    },

    async refreshGameFromEvents(gameId, generation) {
      if (this.gameEventRefreshPending) return;
      this.gameEventRefreshPending = true;
      let failures = 0;
      try {
        while (
          generation === this.gameEventGeneration &&
          this.game?.id === gameId &&
          this.gameEventTargetVersion > this.timelineStateVersion
        ) {
          let response = null;
          try {
            response = await this.gameRefreshResponse(gameId);
          } catch {}
          if (generation !== this.gameEventGeneration || this.game?.id !== gameId) return;
          if (response?.ok && response.game?.id && Number(response.stateVersion || 0) > this.timelineStateVersion) {
            const wasViewingLatest = !this.historyStepLoading && this.viewStep === this.currentStep;
            if (wasViewingLatest) {
              if (!this.preserveStepURL) {
                response = await this.followSelectedGame(response);
                if (generation !== this.gameEventGeneration || this.game?.id !== gameId) return;
                if (!response.ok) {
                  this.messages = [...(response.messages || []), ...(response.errors || [])];
                  failures += 1;
                  if (failures >= 4 || !(await this.waitForGameEventRetry(100 * 2 ** (failures - 1), generation))) break;
                  continue;
                }
                if (response.game?.id !== gameId) {
                  await this.setGameFromResponse(response, {
                    resetSelection: true,
                    allowGameChange: true,
                    preserveStepURL: false,
                  });
                  this.messages = [...(response.messages || []), ...(response.errors || [])];
                  return;
                }
              }
              failures = 0;
              await this.setGameFromResponse(response);
              if (generation !== this.gameEventGeneration || this.game?.id !== gameId) return;
              this.messages = [...(response.messages || []), ...(response.errors || [])];
            } else {
              const applied = this.applyTimelineFromResponse(response);
              if (applied) this.applyAuthoritativeHistoryMetadata(response);
              if (applied && !this.forkOriginView && this.viewStep > this.currentStep) {
                await this.setGameFromResponse(response, { resetSelection: true });
                this.messages = ["The viewed history step was removed; showing the latest surviving step."];
              }
            }
            continue;
          }
          failures += 1;
          if (failures >= 4 || !(await this.waitForGameEventRetry(100 * 2 ** (failures - 1), generation))) break;
        }
      } finally {
        if (generation === this.gameEventGeneration) this.gameEventRefreshPending = false;
      }
      if (
        generation !== this.gameEventGeneration ||
        this.game?.id !== gameId ||
        this.gameEventTargetVersion <= this.timelineStateVersion
      ) return;
      gameEventSource?.close();
      gameEventSource = null;
      this.gameEventGameId = "";
      setTimeout(() => {
        if (generation === this.gameEventGeneration && this.game?.id === gameId) this.startGameEvents();
      }, 1000);
    },

    async followForkFromEvents(sourceGameId, childGameId, generation, notification) {
      if (this.gameEventForkPending || !childGameId || childGameId === sourceGameId) return;
      if (this.preserveStepURL) {
        this.gameEventTargetVersion = Math.max(this.gameEventTargetVersion, Number(notification?.stateVersion || 0));
        await this.refreshGameFromEvents(sourceGameId, generation);
        return;
      }
      const navigationGeneration = this.navigationGeneration;
      this.gameEventForkPending = true;
      let response = null;
      try {
        for (let attempt = 0; attempt < 4; attempt += 1) {
          if (generation !== this.gameEventGeneration || this.game?.id !== sourceGameId) return;
          try {
            response = await this.api(`/api/games/${encodeURIComponent(childGameId)}`);
          } catch {}
          if (response?.ok && response.game?.id) {
            response = await this.followSelectedGame(response);
            if (response?.ok && response.game?.id) break;
          }
          response = null;
          if (!(await this.waitForGameEventRetry(100 * 2 ** attempt, generation))) return;
        }
        if (
          !response &&
          !this.preserveStepURL &&
          navigationGeneration === this.navigationGeneration &&
          generation === this.gameEventGeneration &&
          this.game?.id === sourceGameId
        ) {
          this.gameEventTargetVersion = Math.max(
            this.gameEventTargetVersion,
            Number(notification?.stateVersion || 0),
            this.timelineStateVersion + 1,
          );
          await this.refreshGameFromEvents(sourceGameId, generation);
          return;
        }
        if (
          !response ||
          this.preserveStepURL ||
          navigationGeneration !== this.navigationGeneration ||
          generation !== this.gameEventGeneration ||
          this.game?.id !== sourceGameId
        ) return;
        this.copyPlayerAccessTokens(sourceGameId, response.game.id);
        await this.setGameFromResponse(response, {
          resetSelection: true,
          allowGameChange: true,
          preserveStepURL: false,
        });
        this.messages = [
          ...(notification?.messages || []),
          ...(response.messages || []),
          ...(response.errors || []),
        ];
      } finally {
        if (generation === this.gameEventGeneration) this.gameEventForkPending = false;
      }
    },

    startGameEvents() {
      const gameId = this.game?.id;
      if (!gameId || typeof EventSource === "undefined") {
        this.closeGameEvents();
        return;
      }
      if (gameEventSource && this.gameEventGameId === gameId) return;
      this.closeGameEvents();
      const generation = this.gameEventGeneration;
      const source = new EventSource(`/api/games/${encodeURIComponent(gameId)}/events`);
      gameEventSource = source;
      this.gameEventGameId = gameId;
      source.addEventListener("state", (event) => {
        let notification;
        try {
          notification = JSON.parse(event.data);
        } catch {
          return;
        }
        if (generation !== this.gameEventGeneration || this.game?.id !== gameId) return;
        const notifiedGameId = notification.game?.id;
        if (notifiedGameId && notifiedGameId !== gameId) {
          void this.followForkFromEvents(gameId, notifiedGameId, generation, notification);
          return;
        }
        if (Number(notification.stateVersion || 0) <= this.timelineStateVersion) return;
        this.gameEventTargetVersion = Math.max(this.gameEventTargetVersion, Number(notification.stateVersion || 0));
        void this.refreshGameFromEvents(gameId, generation);
      });
    },

    async showNewGameConfig() {
      this.enterGameDisplay();
      await this.openNewGameConfig();
    },


    async showBattlemapEditor() {
      window.location.href = "/battlemaps";
    },

    async openNewGameConfig() {
      await Promise.all([this.loadBattlemaps(), this.loadArmies()]);
      this.newGameConfigOpen = true;
      this.ensureCameraForCurrentMap();
    },

    closeNewGameConfig() {
      if (this.game) this.newGameConfigOpen = false;
    },

    setupPayload() {
      const parseBase = (value) => {
        const [baseWidthMm, baseDepthMm] = value.split("x").map((v) => Number(v));
        return { baseWidthMm, baseDepthMm };
      };
      return {
        battlemapId: this.setup.battlemapId,
        player1ArmyId: this.setup.player1ArmyId,
        player2ArmyId: this.setup.player2ArmyId,
        player1Control: this.setup.player1Control,
        player2Control: this.setup.player2Control,
        player1Units: this.setup.player1ArmyId ? [] : this.setup.player1.units.map((unit) => ({ ...parseBase(unit.base), count: unit.count })),
        player2Units: this.setup.player2ArmyId ? [] : this.setup.player2.units.map((unit) => ({ ...parseBase(unit.base), count: unit.count })),
      };
    },

    playerAccessStorageKey(gameId, playerId) {
      return `miniswar:game:${String(gameId)}:player:${String(playerId)}:access-token`;
    },

    pendingJoinStorageKey() {
      return "miniswar:pending-join";
    },

    pendingJoins() {
      try {
        const stored = JSON.parse(sessionStorage.getItem(this.pendingJoinStorageKey()) || "[]");
        const candidates = Array.isArray(stored) ? stored : [stored];
        return candidates.filter(
          (pending) =>
            typeof pending?.joinKey === "string" &&
            pending.joinKey.startsWith("join_") &&
            typeof pending?.redemptionKey === "string" &&
            /^redeem_[a-f0-9]{64}$/.test(pending.redemptionKey),
        );
      } catch {}
      return [];
    },

    pendingJoin(joinKey = "") {
      const pending = this.pendingJoins();
      if (joinKey) return pending.find((entry) => entry.joinKey === joinKey) || null;
      return pending.at(-1) || null;
    },

    persistPendingJoin(joinKey, redemptionKey) {
      try {
        const stored = this.pendingJoins();
        if (stored.some((entry) => entry.joinKey === joinKey && entry.redemptionKey === redemptionKey)) return true;
        const pending = stored.filter((entry) => entry.joinKey !== joinKey);
        pending.push({ joinKey, redemptionKey });
        sessionStorage.setItem(this.pendingJoinStorageKey(), JSON.stringify(pending));
        return true;
      } catch {
        return false;
      }
    },

    clearPendingJoin(joinKey) {
      try {
        const pending = this.pendingJoins().filter((entry) => entry.joinKey !== joinKey);
        if (pending.length) sessionStorage.setItem(this.pendingJoinStorageKey(), JSON.stringify(pending));
        else sessionStorage.removeItem(this.pendingJoinStorageKey());
      } catch {}
    },

    persistPlayerAccessToken(gameId, playerId, accessToken) {
      if (!gameId || playerId === undefined || playerId === null || !accessToken) return false;
      const key = this.playerAccessStorageKey(gameId, playerId);
      this.playerAccessTokens = {
        ...this.playerAccessTokens,
        [key]: accessToken,
      };
      try {
        localStorage.setItem(key, accessToken);
        return true;
      } catch {
        // The in-memory copy keeps this tab usable when persistent storage is unavailable.
        return false;
      }
    },

    persistHumanAccessTokens(gameId, playerAccess = []) {
      if (!gameId) return;
      for (const access of playerAccess) {
        if (access?.control !== "human" || !access.accessToken) continue;
        this.playerAccessTokens = {
          ...this.playerAccessTokens,
          [this.playerAccessStorageKey(gameId, access.playerId)]: access.accessToken,
        };
        try {
          localStorage.setItem(this.playerAccessStorageKey(gameId, access.playerId), access.accessToken);
        } catch {
          // The in-memory copy keeps this tab usable when persistent storage is unavailable.
        }
      }
    },

    playerAccessToken(gameId, playerId) {
      if (!gameId || playerId === undefined || playerId === null) return "";
      const key = this.playerAccessStorageKey(gameId, playerId);
      if (this.playerAccessTokens[key]) return this.playerAccessTokens[key];
      try {
        return localStorage.getItem(key) || "";
      } catch {
        return "";
      }
    },

    cachedPlayerAccessEntries(gameId) {
      if (!gameId) return [];
      const prefix = `miniswar:game:${String(gameId)}:player:`;
      const suffix = ":access-token";
      const tokens = new Map();
      const collect = (key, token) => {
        if (!key.startsWith(prefix) || !key.endsWith(suffix) || !token) return;
        const playerId = Number(key.slice(prefix.length, -suffix.length));
        if (Number.isInteger(playerId) && playerId > 0) tokens.set(playerId, token);
      };
      for (const [key, token] of Object.entries(this.playerAccessTokens)) collect(key, token);
      try {
        for (let index = 0; index < localStorage.length; index += 1) {
          const key = localStorage.key(index);
          if (key) collect(key, localStorage.getItem(key));
        }
      } catch {}
      return [...tokens.entries()].map(([playerId, accessToken]) => ({ playerId, accessToken }));
    },

    preferredPlayerAccessToken(gameId) {
      const entries = this.cachedPlayerAccessEntries(gameId);
      const preferredPlayerIds = [
        this.assignedPlayerGameId === gameId ? this.assignedPlayerId : null,
        this.currentTurnPlayerId(),
        this.game?.activePlayer,
      ];
      for (const playerId of preferredPlayerIds) {
        const preferred = entries.find((entry) => entry.playerId === Number(playerId));
        if (preferred) return preferred.accessToken;
      }
      return entries[0]?.accessToken || "";
    },

    copyPlayerAccessTokens(sourceGameId, childGameId) {
      if (!sourceGameId || !childGameId || sourceGameId === childGameId) return;
      for (const entry of this.cachedPlayerAccessEntries(sourceGameId)) {
        this.persistPlayerAccessToken(childGameId, entry.playerId, entry.accessToken);
      }
    },

    canControlPlayer(playerId) {
      if (!this.game) return false;
      if (!this.gameAccessRequired) return true;
      if (playerId === undefined || playerId === null) return false;
      return Boolean(this.playerAccessToken(this.game.id, playerId));
    },

    currentTurnPlayerId() {
      if (!this.game || this.game.phase === "complete") return null;
      const pending = this.pendingChoice();
      if (pending) return pending.playerId ?? pending.player ?? this.game.activePlayer;
      const combatChoice = this.pendingCombatChoice();
      if (combatChoice) return combatChoice.winningPlayerId ?? this.game.activePlayer;
      if (this.isSetupPhase()) return this.currentPlacementUnit()?.playerId ?? null;
      return this.game.currentActivation?.playerId ?? this.game.activePlayer ?? null;
    },

    canControlCurrentTurn() {
      if (!this.game) return false;
      const playerId = this.currentTurnPlayerId();
      return playerId === null || this.canControlPlayer(playerId);
    },

    waitingForPlayerMessage() {
      const playerId = this.currentTurnPlayerId();
      if (playerId === null || this.canControlPlayer(playerId)) return "";
      return `Waiting for Player ${playerId}.`;
    },

    showRemoteJoinKeys(playerAccess = []) {
      this.remoteJoinKeys = playerAccess
        .filter((access) => access?.control === "remote" && access.joinKey)
        .map((access) => ({ playerId: access.playerId, joinKey: access.joinKey }));
      this.remoteJoinKeyCopyStatus = {};
      this.remoteJoinKeysOpen = this.remoteJoinKeys.length > 0;
      if (this.remoteJoinKeysOpen) {
        this.$nextTick(() => this.$refs.remoteJoinKeysDialog?.focus());
      }
    },

    dismissRemoteJoinKeys() {
      this.remoteJoinKeysOpen = false;
      this.remoteJoinKeys = [];
      this.remoteJoinKeyCopyStatus = {};
    },

    async copyRemoteJoinKey(access) {
      if (!access?.joinKey) return;
      try {
        if (!navigator.clipboard?.writeText) throw new Error("Clipboard unavailable");
        await navigator.clipboard.writeText(access.joinKey);
        this.remoteJoinKeyCopyStatus = {
          ...this.remoteJoinKeyCopyStatus,
          [access.playerId]: "Copied.",
        };
      } catch {
        this.remoteJoinKeyCopyStatus = {
          ...this.remoteJoinKeyCopyStatus,
          [access.playerId]: "Copy failed. Select and copy the key manually.",
        };
      }
    },

    addSetupUnit(playerId) {
      const player = playerId === 1 ? this.setup.player1 : this.setup.player2;
      player.units.push({ base: player.base, count: player.count });
    },

    removeSetupUnit(playerId, index) {
      const units = playerId === 1 ? this.setup.player1.units : this.setup.player2.units;
      if (units.length > 1) units.splice(index, 1);
    },

    async createGame() {
      this.dismissRemoteJoinKeys();
      await Promise.all([this.loadBattlemaps(), this.loadArmies()]);
      const response = await this.api("/api/games", {
        method: "POST",
        body: JSON.stringify(this.setupPayload()),
      });
      if (response.ok) {
        this.persistHumanAccessTokens(response.game?.id, response.playerAccess || []);
        this.showRemoteJoinKeys(response.playerAccess || []);
        this.newGameConfigOpen = false;
        await this.setGameFromResponse(response, {
          resetSelection: true,
          readOnly: false,
          allowGameChange: true,
          preserveStepURL: false,
        });
      }
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async loadBattlemaps() {
      const response = await this.api("/api/battlemaps");
      if (response.ok) {
        this.battlemaps = response.battlemaps || [];
        if (!this.setup.battlemapId && this.battlemaps[0]) this.setup.battlemapId = this.battlemaps[0].id;
        if (this.setup.battlemapId && !this.battlemaps.some((battlemap) => battlemap.id === this.setup.battlemapId) && this.battlemaps[0]) {
          this.setup.battlemapId = this.battlemaps[0].id;
        }
        this.ensureCameraForCurrentMap();
      }
      if (!response.ok) {
        this.messages = [...(response.messages || []), ...(response.errors || [])];
      }
    },

    async loadArmies({ defaultSelections = false } = {}) {
      const response = await this.api("/api/armies");
      if (response.ok) {
        this.armies = response.armies || [];
        if (defaultSelections && !this.armyDefaultsApplied) {
          if (!this.setup.player1ArmyId && this.armies[0]) this.setup.player1ArmyId = this.armies[0].id;
          if (!this.setup.player2ArmyId && this.armies[1]) this.setup.player2ArmyId = this.armies[1].id;
          this.armyDefaultsApplied = true;
        }
      }
    },


    cloneBattlemap(battlemap) {
      return JSON.parse(JSON.stringify(battlemap));
    },
    battlemapJSONFeedback(payload) {
      return [
        ...(Array.isArray(payload?.messages) ? payload.messages : []),
        ...(Array.isArray(payload?.errors) ? payload.errors : []),
      ]
        .filter((message) => typeof message === "string" && message.trim())
        .map((message) => message.trim());
    },

    async readBattlemapJSONResponse(response) {
      try {
        return await response.json();
      } catch {
        return null;
      }
    },

    battlemapJSONFilename(response, battlemap) {
      const disposition = response?.headers?.get("Content-Disposition") || "";
      const encodedMatch = disposition.match(/filename\*\s*=\s*(?:UTF-8'')?([^;]+)/i);
      const filenameMatch = disposition.match(/filename\s*=\s*(?:"([^"]+)"|([^;]+))/i);
      let filename = encodedMatch?.[1] || filenameMatch?.[1] || filenameMatch?.[2] || "";
      filename = filename.trim().replace(/^["']|["']$/g, "");
      try {
        filename = decodeURIComponent(filename);
      } catch {
        filename = "";
      }
      filename = (filename.split(/[\\/]/).pop() || "")
        .replace(/[\u0000-\u001f\u007f]/g, "")
        .replace(/[<>:"|?*]/g, "-")
        .trim();
      if (!filename) {
        const stem = String(battlemap?.name || "battlemap")
          .normalize("NFKD")
          .replace(/[\u0300-\u036f]/g, "")
          .toLocaleLowerCase()
          .replace(/[^a-z0-9]+/g, "-")
          .replace(/^-+|-+$/g, "");
        filename = `${stem || "battlemap"}.json`;
      } else if (!filename.toLocaleLowerCase().endsWith(".json")) {
        filename += ".json";
      }
      return filename;
    },

    chooseBattlemapJSONFile() {
      if (this.battlemapJSONBusy) return false;
      this.$refs.battlemapJSONFile?.click();
      return true;
    },

    async saveBattlemapJSON() {
      if (!this.editorBattlemap || this.battlemapJSONBusy) return false;
      const battlemap = this.cloneBattlemap(this.editorBattlemap);
      this.battlemapJSONBusy = "save";
      this.messages = [];
      try {
        const portableDocument = {
          format: "miniswar-battlemap",
          version: 1,
          name: battlemap.name,
          widthMm: battlemap.widthMm,
          heightMm: battlemap.heightMm,
          terrains: battlemap.terrains || [],
        };
        const response = await fetch("/api/battlemaps/validate", {
          method: "POST",
          headers: { Accept: "application/json", "Content-Type": "application/json" },
          body: JSON.stringify(portableDocument),
        });
        const payload = await this.readBattlemapJSONResponse(response);
        if (!response.ok || !payload?.ok) {
          const status = response.status ? ` (HTTP ${response.status})` : "";
          this.messages = this.battlemapJSONFeedback(payload);
          if (!this.messages.length) this.messages = [`Could not save ${battlemap.name} as JSON${status}. Fix the battlemap and try again.`];
          return false;
        }
        const filename = this.battlemapJSONFilename(null, battlemap);
        const blob = new Blob([`${JSON.stringify(portableDocument, null, 2)}\n`], { type: "application/json" });
        const objectURL = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = objectURL;
        link.download = filename;
        link.hidden = true;
        try {
          document.body.appendChild(link);
          link.click();
        } finally {
          link.remove();
          URL.revokeObjectURL(objectURL);
        }
        this.messages = [`Saved ${battlemap.name} as ${filename}.`];
        return true;
      } catch (error) {
        const detail = error instanceof Error && error.message ? `: ${error.message}` : "";
        this.messages = [`Could not save ${battlemap.name} as JSON${detail}. Check your connection and try again.`];
        return false;
      } finally {
        this.battlemapJSONBusy = "";
      }
    },

    async loadBattlemapJSON(event) {
      const input = event?.target;
      const file = input?.files?.[0];
      if (!file) {
        if (input) input.value = "";
        return false;
      }
      if (this.battlemapJSONBusy) {
        input.value = "";
        return false;
      }

      const fileLabel = file.name || "selected file";
      const generation = this.battlemapSelectionGeneration;
      this.battlemapJSONBusy = "load";
      this.messages = [];
      try {
        let portableDocument;
        try {
          portableDocument = JSON.parse(await file.text());
        } catch {
          this.messages = [`${fileLabel} is not valid JSON. Choose a JSON file exported from a battlemap.`];
          return false;
        }

        const response = await fetch("/api/battlemaps/import", {
          method: "POST",
          headers: { Accept: "application/json", "Content-Type": "application/json" },
          body: JSON.stringify(portableDocument),
        });
        const payload = await this.readBattlemapJSONResponse(response);
        if (!response.ok || !payload?.ok || !payload?.battlemap?.id) {
          const status = response.status ? ` (HTTP ${response.status})` : "";
          this.messages = this.battlemapJSONFeedback(payload);
          if (!this.messages.length) this.messages = [`Could not load ${fileLabel}${status}. Check that it is a battlemap JSON export.`];
          return false;
        }

        await this.loadBattlemaps();
        if (generation !== this.battlemapSelectionGeneration) return false;
        this.selectBattlemapForEdit(payload.battlemap.id);
        if (this.editorBattlemap?.id !== payload.battlemap.id) {
          this.messages = [`Imported ${payload.battlemap.name || fileLabel}, but could not select the new battlemap. Refresh and choose it from Maps.`];
          return false;
        }
        this.setup.battlemapId = payload.battlemap.id;
        this.renderArena();
        this.messages = [
          `Loaded ${this.editorBattlemap.name} from ${fileLabel}.`,
          ...this.battlemapJSONFeedback(payload),
        ];
        return true;
      } catch (error) {
        const detail = error instanceof Error && error.message ? `: ${error.message}` : "";
        this.messages = [`Could not load ${fileLabel}${detail}. Check your connection and try again.`];
        return false;
      } finally {
        this.battlemapJSONBusy = "";
        input.value = "";
      }
    },


    selectBattlemapForEdit(id) {
      const battlemap = this.battlemaps.find((candidate) => candidate.id === id);
      if (!battlemap) return;
      this.battlemapSelectionGeneration += 1;
      this.editorBattlemap = this.cloneBattlemap(battlemap);
      this.editorBattlemap.isBuiltin = Boolean(this.editorBattlemap.isBuiltin);
      this.editorBattlemap.terrains ||= [];
      this.selectedTerrainId = this.editorBattlemap.terrains[0]?.id || "";
      void this.renderEditorTerrainSoon();
    },

    newBattlemap() {
      this.battlemapSelectionGeneration += 1;
      this.editorBattlemap = {
        id: "",
        name: "New Battlemap",
        isBuiltin: false,
        widthMm: 760,
        heightMm: 520,
        terrains: [],
      };
      this.selectedTerrainId = "";
      void this.renderEditorTerrainSoon();
    },

    editorViewBox() {
      const battlemap = this.editorBattlemap || { widthMm: 760, heightMm: 520 };
      return `0 0 ${battlemap.widthMm || 760} ${battlemap.heightMm || 520}`;
    },

    async renderEditorTerrainSoon() {
      await this.$nextTick();
      await new Promise((resolve) => requestAnimationFrame(resolve));
      this.renderEditorTerrain();
    },

    renderEditorTerrain() {
      const root = this.$refs.editorTerrain;
      if (!root) return;
      root.replaceChildren();
      for (const terrain of this.editorBattlemap?.terrains || []) {
        if (terrain.shape !== "rect") continue;
        const group = this.svgElement("g", {
          class: "terrain-editor-item",
          role: "button",
          tabindex: "0",
          "aria-label": `Edit ${terrain.label || terrain.type} terrain`,
        });
        const select = () => {
          this.selectedTerrainId = terrain.id;
          this.renderEditorTerrain();
        };
        group.addEventListener("click", select);
        group.addEventListener("keydown", (event) => {
          if (event.key !== "Enter" && event.key !== " ") return;
          event.preventDefault();
          select();
        });
        group.appendChild(this.svgElement("title")).textContent = `${terrain.label || terrain.type}: ${terrain.type} terrain`;
        group.appendChild(this.svgElement("rect", {
          x: terrain.x,
          y: terrain.y,
          width: terrain.width,
          height: terrain.height,
          class: `terrain ${terrain.type}${this.selectedTerrainId === terrain.id ? " selected" : ""}`,
        }));
        const label = this.svgElement("text", {
          x: terrain.x + terrain.width / 2,
          y: terrain.y + terrain.height / 2 + 4,
          "text-anchor": "middle",
          class: `terrain-label ${terrain.type}`,
        });
        label.textContent = terrain.label;
        group.appendChild(label);
        root.appendChild(group);
      }
    },

    selectedTerrain() {
      return this.editorBattlemap?.terrains?.find((terrain) => terrain.id === this.selectedTerrainId) || null;
    },

    updateEditorTerrainTypeLabel() {
      const terrain = this.selectedTerrain();
      if (!terrain) return;
      const genericLabels = new Set(["path", "rough", "water", "impassable", "passable obstacle", "passable_obstacle"]);
      if (genericLabels.has(String(terrain.label || "").trim().toLocaleLowerCase())) {
        terrain.label = terrain.type.replaceAll("_", " ");
      }
      this.renderEditorTerrain();
    },

    addEditorTerrain() {
      if (!this.editorBattlemap) return;
      this.editorBattlemap.terrains ||= [];
      const index = this.editorBattlemap.terrains.length + 1;
      const terrain = {
        id: `terrain-${Date.now()}`,
        type: "rough",
        label: "rough",
        shape: "rect",
        x: 25 * index,
        y: 25 * index,
        width: 100,
        height: 75,
      };
      this.editorBattlemap.terrains.push(terrain);
      this.selectedTerrainId = terrain.id;
      this.renderEditorTerrain();
    },

    deleteEditorTerrain() {
      if (!this.editorBattlemap || !this.selectedTerrainId) return;
      this.editorBattlemap.terrains = (this.editorBattlemap.terrains || []).filter((terrain) => terrain.id !== this.selectedTerrainId);
      this.selectedTerrainId = this.editorBattlemap.terrains[0]?.id || "";
      this.renderEditorTerrain();
    },

    async saveEditorBattlemap() {
      if (!this.editorBattlemap) return;
      const method = this.editorBattlemap.id ? "PATCH" : "POST";
      const path = this.editorBattlemap.id ? `/api/battlemaps/${this.editorBattlemap.id}` : "/api/battlemaps";
      const wasNew = !this.editorBattlemap.id;
      const response = await this.api(path, { method, body: JSON.stringify(this.editorBattlemap) });
      if (response.ok) {
        await this.loadBattlemaps();
        this.selectBattlemapForEdit(response.battlemap.id);
        if (wasNew) this.setup.battlemapId = response.battlemap.id;
        else this.setup.battlemapId ||= response.battlemap.id;
        this.renderArena();
      }
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async deleteEditorBattlemap() {
      if (!this.editorBattlemap?.id) return;
      const response = await this.api(`/api/battlemaps/${this.editorBattlemap.id}`, { method: "DELETE" });
      if (response.ok) {
        await this.loadBattlemaps();
        const first = this.battlemaps[0];
        if (first) this.selectBattlemapForEdit(first.id);
        else this.newBattlemap();
        if (!this.battlemaps.some((battlemap) => battlemap.id === this.setup.battlemapId)) {
          this.setup.battlemapId = this.battlemaps[0]?.id || "";
        }
        this.renderArena();
      }
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    gameRouteReference() {
      const match = window.location.pathname.match(/^\/games\/([^/]+)(?:(?:\/steps\/(\d+))|(\/fork-origin))?\/?$/);
      if (!match) return null;
      return {
        id: decodeURIComponent(match[1]),
        step: match[2] === undefined ? null : Number(match[2]),
        origin: Boolean(match[3]),
      };
    },

    async selectedSessionForGame(gameId) {
      for (const access of this.cachedPlayerAccessEntries(gameId)) {
        let response = null;
        try {
          response = await this.api("/api/games/session", {
            headers: { Authorization: `Bearer ${access.accessToken}` },
          });
        } catch {}
        if (!response?.ok || !response.game?.id) continue;
        this.copyPlayerAccessTokens(gameId, response.game.id);
        this.persistPlayerAccessToken(response.game.id, response.playerId, access.accessToken);
        return response;
      }
      return null;
    },

    async followSelectedGame(response) {
      const visited = new Set();
      while (response?.ok && response.game?.id && response.game.selectedGameId) {
        if (response.game.selectedGameId === response.game.id || visited.has(response.game.id)) {
          return {
            ok: false,
            errors: ["Unable to resume the selected game because its branch selection is invalid."],
          };
        }
        visited.add(response.game.id);
        const selectedGameId = response.game.selectedGameId;
        let selected = null;
        try {
          selected = await this.api(`/api/games/${encodeURIComponent(selectedGameId)}`);
        } catch {
          return {
            ok: false,
            errors: [`Unable to load selected game ${selectedGameId}. Check your connection and try again.`],
          };
        }
        if (!selected?.ok || !selected.game?.id || visited.has(selected.game.id)) {
          return {
            ok: false,
            errors: [
              ...(selected?.errors || []),
              ...(selected?.messages || []),
              `Unable to load selected game ${selectedGameId}.`,
            ],
          };
        }
        this.copyPlayerAccessTokens(response.game.id, selected.game.id);
        response = selected;
      }
      return response;
    },

    async loadGameFromLocation() {
      const reference = this.gameRouteReference();
      if (!reference) return false;
      this.enterGameDisplay();
      const path =
        reference.origin
          ? `/api/games/${encodeURIComponent(reference.id)}/fork-origin`
          : reference.step === null
          ? `/api/games/${encodeURIComponent(reference.id)}`
          : `/api/games/${encodeURIComponent(reference.id)}/steps/${reference.step}`;
      const selectedSession = reference.step === null && !reference.origin
        ? await this.selectedSessionForGame(reference.id)
        : null;
      let response = selectedSession || await this.api(path);
      if (reference.step === null && !reference.origin) response = await this.followSelectedGame(response);
      if (response.ok) {
        this.placementPreview = null;
        const installed = await this.setGameFromResponse(response, {
          resetSelection: true,
          allowGameChange: true,
          preserveStepURL: reference.step !== null || reference.origin,
          forkOriginView: reference.origin,
        });
        if (!installed) return true;
        const resumedChild = reference.step === null && response.game?.id !== reference.id;
        this.messages = [resumedChild
          ? `Resumed selected game ${response.game.id}.`
          : `Loaded game ${reference.id} at step ${this.viewStep}.`];
        if (this.isReadOnlyGame()) this.messages.push(this.readOnlyGameMessage());
        return true;
      }
      this.messages = [...(response.messages || []), ...(response.errors || [])];
      return true;
    },

    gameStep(game = this.game) {
      return game?.actionHistory?.length || 0;
    },

    gameURL(game = this.game, step = game === this.game ? this.viewStep : this.gameStep(game), preserveStep = false) {
      if (!game?.id) return "/";
      if (game === this.game && this.forkOriginView) {
        return `/games/${encodeURIComponent(game.id)}/fork-origin`;
      }
      if (!preserveStep && game === this.game && step === this.currentStep && !this.isReadOnlyGame()) {
        return `/games/${encodeURIComponent(game.id)}`;
      }
      return `/games/${encodeURIComponent(game.id)}/steps/${step}`;
    },

    savedGameURL(saved) {
      return `/games/${encodeURIComponent(saved.id)}`;
    },

    parentGameURL() {
      if (!this.game?.parentGameId) return "";
      return `/games/${encodeURIComponent(this.game.id)}/fork-origin`;
    },

    syncGameURL(game = this.game, options = {}) {
      if (!game?.id) return;
      const nextPath = this.gameURL(game, this.viewStep, Boolean(options.preserveStep));
      if (window.location.pathname === nextPath && !window.location.search && !window.location.hash) return;
      window.history.replaceState({ gameId: game.id, step: this.viewStep }, "", nextPath);
    },

    isReadOnlyGame() {
      return Boolean(this.gameReadOnly || this.viewStep < this.currentStep);
    },

    readOnlyGameMessage() {
      const next = `Step ${this.viewStep} is read-only. Return to step ${this.currentStep} to play`;
      return this.canForkViewedStep() ? `${next}, or fork here.` : `${next}.`;
    },

    rejectReadOnlyAction() {
      if (this.historyStepLoading) {
        this.placementPreview = null;
        this.clearActiveCommand();
        this.messages = ["Wait for history navigation to finish before taking an action."];
        this.renderArena();
        return true;
      }
      if (!this.isReadOnlyGame()) return false;
      this.placementPreview = null;
      this.clearActiveCommand();
      this.messages = [this.readOnlyGameMessage()];
      this.renderArena();
      return true;
    },

    timelineStep(action, offset = 0) {
      const index = Number(action?.index);
      return Number.isInteger(index) && index >= 0 ? index + 1 : offset + 1;
    },

    async viewGameStep(step) {
      const requestedStep = Number(step);
      if (
        this.historyStepLoading ||
        !this.game?.id ||
        !Number.isInteger(requestedStep) ||
        requestedStep < 0 ||
        requestedStep > this.currentStep
      ) return;
      this.navigationGeneration += 1;
      this.historyStepLoading = true;
      const gameId = this.game.id;
      try {
        const response = await this.api(`/api/games/${encodeURIComponent(gameId)}/steps/${requestedStep}`);
        if (this.game?.id !== gameId) return;
        if (!response.ok) {
          this.messages = [...(response.messages || []), ...(response.errors || [])];
          return;
        }
        const installed = await this.setGameFromResponse(response, {
          resetSelection: true,
          preserveStepURL: requestedStep < this.currentStep,
          forkOriginView: false,
        });
        if (!installed) return;
        this.placementPreview = null;
        this.messages = [`Viewing step ${this.viewStep} of ${this.currentStep}.`];
        if (this.isReadOnlyGame()) this.messages.push(this.readOnlyGameMessage());
      } catch {
        if (this.game?.id === gameId) {
          this.messages = ["Unable to load that history step. Check your connection and try again."];
        }
      } finally {
        this.historyStepLoading = false;
      }
    },

    canForkViewedStep() {
      return Boolean(
        this.game?.id &&
        !this.historyStepLoading &&
        !this.game.selectedGameId &&
        this.viewStep >= 0 &&
        this.viewStep < this.currentStep &&
        this.forkRequesterPlayerId(this.game.id) !== null
      );
    },

    forkRequesterPlayerId(gameId) {
      const cached = this.cachedPlayerAccessEntries(gameId);
      const assigned = this.assignedPlayerGameId === gameId ? Number(this.assignedPlayerId) : null;
      if ((assigned === 1 || assigned === 2) && (!this.gameAccessRequired || cached.some((entry) => entry.playerId === assigned))) {
        return assigned;
      }
      const current = Number(this.currentTurnPlayerId() || this.game?.activePlayer);
      if (cached.some((entry) => entry.playerId === current)) return current;
      if (cached.length === 1) return cached[0].playerId;
      if (this.gameAccessRequired) return null;
      return current === 1 || current === 2 ? current : 1;
    },

    async forkHere() {
      if (!this.canForkViewedStep()) return;
      const sourceGameId = this.game.id;
      const step = this.viewStep;
      const playerId = this.forkRequesterPlayerId(sourceGameId);
      if (playerId === null) return;
      const token = this.playerAccessToken(sourceGameId, playerId);
      const headers = token ? { Authorization: `Bearer ${token}` } : {};
      const navigationContext = this.gameNavigationContext();
      this.forkLoading = true;
      try {
        const response = await this.api(`/api/games/${encodeURIComponent(sourceGameId)}/fork`, {
          method: "POST",
          headers,
          body: JSON.stringify({
            expectedStateVersion: this.timelineStateVersion,
            playerId,
            step,
          }),
        });
        if (!this.gameNavigationIsCurrent(navigationContext) || this.game?.id !== sourceGameId) return;
        if (!response.ok || !response.game?.id) {
          const reconciled = await this.installMutationResponse(response, navigationContext, { resetSelection: true });
          if (!reconciled) return;
          this.messages = [...(response.messages || []), ...(response.errors || [])];
          return;
        }
        const installed = await this.installMutationResponse(response, navigationContext, { resetSelection: true });
        if (!installed) return;
        this.messages = [...(response.messages || []), ...(response.errors || [])];
      } catch {
        if (this.game?.id === sourceGameId) {
          this.messages = ["Unable to fork this game. Check your connection and try again."];
        }
      } finally {
        this.forkLoading = false;
      }
    },

    formatDate(value) {
      if (!value) return "";
      const date = new Date(value);
      if (Number.isNaN(date.getTime())) return value;
      return date.toLocaleString();
    },

    sortSavedGames(key) {
      const sortableKeys = ["createdAt", "status", "winnerPlayerId", "actionCount", "player1Race", "player1Points", "player2Race", "player2Points"];
      if (!sortableKeys.includes(key)) return;
      if (this.gamesSortKey === key) {
        this.gamesSortDirection = this.gamesSortDirection === "asc" ? "desc" : "asc";
        return;
      }
      this.gamesSortKey = key;
      this.gamesSortDirection = "asc";
    },

    sortedSavedGames() {
      const direction = this.gamesSortDirection === "desc" ? -1 : 1;
      const nodes = this.savedGames.map((saved, index) => ({ saved, index }));
      const byID = new Map(nodes.map((node) => [node.saved.id, node]));
      const children = new Map();
      const roots = [];
      const compare = (left, right) => {
        const leftValue = this.savedGameSortValue(left.saved, this.gamesSortKey);
        const rightValue = this.savedGameSortValue(right.saved, this.gamesSortKey);
        if (leftValue < rightValue) return -1 * direction;
        if (leftValue > rightValue) return direction;
        const idComparison = String(left.saved.id || "").localeCompare(String(right.saved.id || ""));
        return idComparison || left.index - right.index;
      };

      for (const node of nodes) {
        const parent = byID.get(node.saved.parentGameId);
        if (!parent || parent === node) {
          roots.push(node);
          continue;
        }
        const siblings = children.get(parent.saved.id) || [];
        siblings.push(node);
        children.set(parent.saved.id, siblings);
      }
      roots.sort(compare);
      for (const siblings of children.values()) siblings.sort(compare);

      const flattened = [];
      const visited = new Set();
      const appendBranch = (node, depth) => {
        if (visited.has(node.saved.id)) return;
        visited.add(node.saved.id);
        flattened.push({ ...node.saved, treeDepth: depth });
        for (const child of children.get(node.saved.id) || []) appendBranch(child, depth + 1);
      };
      for (const root of roots) appendBranch(root, 0);
      for (const node of [...nodes].sort(compare)) appendBranch(node, 0);
      return flattened;
    },

    savedGameSortValue(saved, key) {
      if (key === "createdAt") {
        const timestamp = Date.parse(saved.createdAt);
        return Number.isNaN(timestamp) ? 0 : timestamp;
      }
      if (key === "winnerPlayerId" || key === "actionCount" || key === "player1Points" || key === "player2Points") {
        const value = Number(saved[key]);
        return Number.isFinite(value) ? value : 0;
      }
      return String(saved[key] || "").toLowerCase();
    },

    gamesSortAria(key) {
      return this.gamesSortKey === key ? (this.gamesSortDirection === "desc" ? "descending" : "ascending") : "none";
    },

    gamesSortIndicator(key) {
      if (this.gamesSortKey !== key) return "↕";
      return this.gamesSortDirection === "desc" ? "↓" : "↑";
    },

    gamesSortLabel(key, label) {
      const nextDirection = this.gamesSortKey === key && this.gamesSortDirection === "asc" ? "descending" : "ascending";
      return `Sort by ${label}, ${nextDirection}`;
    },

    savedGameStatusLabel(status) {
      if (status === "active") return "Active";
      if (status === "complete") return "Complete";
      return status || "Unknown";
    },

    savedGameWinnerLabel(winnerPlayerID) {
      if (Number(winnerPlayerID) === 1) return "Player 1";
      if (Number(winnerPlayerID) === 2) return "Player 2";
      return "—";
    },

    async activate() {
      if (this.rejectReadOnlyAction()) return;
      const unit = this.selectedActivatableUnit();
      if (!unit || !this.canActivate()) return;
      this.clearActiveCommand();
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${this.game.id}/activate`, {
        method: "POST",
        body: JSON.stringify({ playerId: this.game.activePlayer, unitId: unit.id }),
      });
      const installed = await this.installMutationResponse(response, navigationContext);
      if (!installed) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async confirmPlacement() {
      if (this.rejectReadOnlyAction()) return;
      const unit = this.currentPlacementUnit();
      if (!unit || !this.canControlPlayer(unit.playerId) || !this.placementPreview || this.hasPendingChoice()) return;
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${this.game.id}/placements`, {
        method: "POST",
        body: JSON.stringify({
          playerId: unit.playerId,
          unitId: unit.id,
          x: this.placementPreview.officerX,
          y: this.placementPreview.officerY,
          facingDeg: this.placementPreview.facingDeg,
        }),
      });
      const installed = await this.installMutationResponse(response, navigationContext, { resetSelection: true });
      if (!installed) return;
      if (response.ok) {
        this.placementPreview = null;
      }
      this.messages = [...(response.messages || []), ...(response.errors || [])];
      if (!response.ok) {
        await this.renderArenaSoon();
      }
    },

    async takeAction(type, options = {}) {
      if (this.rejectReadOnlyAction()) return;
      const unit = this.currentActivationUnit();
      if (!unit || !this.canAct()) return;
      const payload = { playerId: unit.playerId, unitId: unit.id, type };
      if (type === "move") Object.assign(payload, this.move);
      if (type === "pivot") Object.assign(payload, { ...this.pivot, anchorKey: this.pivotAxisKey() });
      Object.assign(payload, options);
      this.clearActiveCommand();
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${this.game.id}/actions`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const installed = await this.installMutationResponse(response, navigationContext, { resetPivotAxis: true });
      if (!installed) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async shootTarget(targetOrUnitId) {
      if (this.rejectReadOnlyAction()) return;
      const unit = this.currentActivationUnit();
      if (!unit || !targetOrUnitId || !this.canAct()) return;
      const target = typeof targetOrUnitId === "string" ? { unitId: targetOrUnitId } : targetOrUnitId;
      const payload = {
        playerId: unit.playerId,
        unitId: unit.id,
        type: "shoot",
        targetUnitId: target.targetUnitId || target.unitId,
      };
      if (Object.hasOwn(target, "useIndirect")) payload.useIndirect = Boolean(target.useIndirect);
      else if (Object.hasOwn(target, "indirect")) payload.useIndirect = Boolean(target.indirect);
      this.clearActiveCommand();
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${this.game.id}/actions`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const installed = await this.installMutationResponse(response, navigationContext, { resetPivotAxis: true });
      if (!installed) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async resolveChoice(option) {
      if (this.rejectReadOnlyAction()) return;
      const pending = this.pendingChoice();
      if (!pending || !option?.id) return;
      const unit = this.game?.units?.find((candidate) => candidate.id === (pending.unitId || pending.unit));
      const playerId = pending.playerId || pending.player || unit?.playerId || this.game.activePlayer;
      if (!this.canControlPlayer(playerId)) return;
      const payload = {
        playerId,
        unitId: pending.unitId || pending.unit || unit?.id || this.currentActivationUnit()?.id,
        type: "resolve_choice",
        choice: option.id,
      };
      for (const key of ["targetUnitId", "targetMiniKey", "dieIndex", "value", "shieldingLevel"]) {
        if (Object.hasOwn(option, key)) payload[key] = option[key];
      }
      const sourceGameId = this.game.id;
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${sourceGameId}/actions`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const installed = await this.installMutationResponse(response, navigationContext, { resetPivotAxis: true });
      if (!installed) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async submitTargetedCommand(target) {
      const type = this.activeCommand?.type;
      if (!["fire_breath", "poisonous_breath"].includes(type) || !target) return;
      const options = { targetUnitId: target.targetUnitId || target.unitId };
      if (type === "fire_breath") {
        if (Object.hasOwn(target, "useIndirect")) options.useIndirect = Boolean(target.useIndirect);
        else if (Object.hasOwn(target, "indirect")) options.useIndirect = Boolean(target.indirect);
        else if (target.los?.indirect) options.useIndirect = true;
      }
      await this.takeAction(type, options);
    },

    async submitActiveTarget(target) {
      if (this.activeCommand?.type === "shoot") {
        await this.shootTarget(target);
        return;
      }
      await this.submitTargetedCommand(target);
    },

    async submitDiscorporateAtPoint(point) {
      if (this.activeCommand?.type !== "discorporate" || !this.canUseAction("discorporate") || !this.discorporatePointIsValid(point)) return;
      await this.takeAction("discorporate", {
        x: Math.round(point.x),
        y: Math.round(point.y),
        facingDeg: Number(this.pivot.facingDeg) || 0,
      });
    },

    async resolveCombatChoice(combatChoice, distanceMm = 0) {
      if (this.rejectReadOnlyAction()) return;
      const choice = this.pendingCombatChoice();
      if (!choice || !this.canControlPlayer(choice.winningPlayerId)) return;
      this.clearActiveCommand();
      const requestedDistanceMm = distanceMm > 0 ? distanceMm : this.defaultCombatChoiceDistance(combatChoice);
      const payload = {
        playerId: choice.winningPlayerId,
        unitId: choice.winningUnitId,
        type: "combat_pushback",
        combatChoice,
      };
      if (requestedDistanceMm > 0) payload.distanceMm = requestedDistanceMm;
      const navigationContext = this.gameNavigationContext();
      const response = await this.api(`/api/games/${this.game.id}/actions`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const installed = await this.installMutationResponse(response, navigationContext, { resetPivotAxis: true });
      if (!installed) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async installMutationResponse(response, navigationContext, options = {}) {
      if (!this.gameNavigationIsCurrent(navigationContext)) return false;
      if (!response?.game?.id) return true;
      const sourceGameId = this.game?.id;
      const responseGameId = response.game.id;
      if (!response.ok && this.preserveStepURL) {
        if (sourceGameId === responseGameId && this.applyTimelineFromResponse(response)) {
          this.applyAuthoritativeHistoryMetadata(response);
        }
        return true;
      }
      const handoff = Boolean(sourceGameId && responseGameId !== sourceGameId);
      if (handoff) this.copyPlayerAccessTokens(sourceGameId, responseGameId);
      return this.setGameFromResponse(response, {
        ...options,
        allowGameChange: handoff,
        ...(handoff ? { preserveStepURL: false, forkOriginView: false } : {}),
      });
    },


    async api(path, options = {}) {
      const request = { ...options };
      const method = String(request.method || "GET").toUpperCase();
      const versionedGameMutation =
        /^\/api\/games\/[^/]+\/(placements|activate|actions|rewind)$/.test(path) ||
        /^\/api\/games\/[^/]+\/fork$/.test(path);
      const authenticatedPlayerMutation = path.match(/^\/api\/games\/([^/]+)\/(placements|activate|actions)$/);
      let body = null;
      if (method === "POST" && request.body && (versionedGameMutation || authenticatedPlayerMutation)) {
        try {
          const parsed = typeof request.body === "string" ? JSON.parse(request.body) : null;
          if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) body = parsed;
        } catch {
          body = null;
        }
      }
      if (this.game && versionedGameMutation && body) {
        if (!Object.prototype.hasOwnProperty.call(body, "expectedStateVersion")) body.expectedStateVersion = this.timelineStateVersion;
        request.body = JSON.stringify(body);
      }

      const headers = new Headers(request.headers || {});
      if (!headers.has("Content-Type")) headers.set("Content-Type", "application/json");
      if (authenticatedPlayerMutation && body) {
        const gameId = this.game?.id || decodeURIComponent(authenticatedPlayerMutation[1]);
        const token = this.playerAccessToken(gameId, body.playerId);
        if (token) headers.set("Authorization", `Bearer ${token}`);
      }
      request.headers = headers;

      const response = await fetch(path, request);
      const payload = await response.json();
      return payload;
    },

    activePlayerUnit() {
      return this.game?.units?.find((unit) => unit.playerId === this.game.activePlayer && this.unitHasActiveMinis(unit));
    },

    unitHasActiveMinis(unit) {
      return Boolean((unit?.minis || []).some((mini) => !mini.removed));
    },

    currentPlacementUnit() {
      if (!this.isSetupPhase()) return null;
      const active = (this.game?.units || []).find((unit) => unit.playerId === this.game.activePlayer && !unit.placed && this.unitHasActiveMinis(unit));
      if (active) return active;
      return (this.game?.units || []).find((unit) => !unit.placed && this.unitHasActiveMinis(unit)) || null;
    },

    selectedActivatableUnit() {
      const selected = this.game?.units?.find((unit) => unit.id === this.selectedUnit);
      if (selected && selected.playerId === this.game.activePlayer && !selected.broken && this.unitHasActiveMinis(selected) && !this.unitActivatedThisRound(selected.id)) {
        return selected;
      }
      return this.activatableUnits()[0];
    },

    activatableUnits() {
      return (this.game?.units || []).filter((unit) => unit.playerId === this.game.activePlayer && !unit.broken && this.unitHasActiveMinis(unit) && !this.unitActivatedThisRound(unit.id));
    },

    unitActivatedThisRound(unitId) {
      return Boolean(this.game?.actionHistory?.some((action) => action.round === this.game.round && action.type === "activate" && action.unitId === unitId));
    },

    currentActivationUnit() {
      const id = this.game?.currentActivation?.unitId;
      return this.game?.units?.find((unit) => unit.id === id);
    },

    selectedUnitObject() {
      if (!this.selectedUnit) return null;
      return this.game?.units?.find((unit) => unit.id === this.selectedUnit) || null;
    },

    detailUnit() {
      return this.currentActivationUnit() || this.selectedUnitObject();
    },

    detailInstructions() {
      if (!this.game) return "Start a new game to configure the battle.";
      if (this.isSetupPhase()) return "Place units:";
      return "Select a unit to inspect its stats.";
    },

    placementCounts() {
      return [1, 2].map((playerId) => {
        const units = (this.game?.units || []).filter((unit) => unit.playerId === playerId && this.unitHasActiveMinis(unit));
        return {
          playerId,
          total: units.length,
          remaining: units.filter((unit) => !unit.placed).length,
        };
      });
    },

    unitStatsEntries(unit) {
      const stats = unit?.stats || {};
      return [
        ["A", stats.a || unit?.activationNumber || "-"],
        ["M", stats.m || Math.round(this.movementLimitForUnit(unit) / 25) || "-"],
        ["F", stats.f || "-"],
        ["S", stats.s || "-"],
        ["D", stats.d || "-"],
        ["CD", stats.cd || "-"],
        ["H", stats.h || unit?.maxHealth || "-"],
      ].map(([label, value]) => ({ label, value }));
    },

    unitHealthLabel(unit) {
      if (!unit) return "-";
      const minis = unit.minis || [];
      if (minis.length) {
        const remainingHealth = minis.reduce((total, mini) => total + (mini.removed ? 0 : Math.max(0, mini.healthRemaining ?? this.miniMaxHealth(mini, unit))), 0);
        const maxHealth = minis.reduce((total, mini) => total + this.miniMaxHealth(mini, unit), 0);
        const active = minis.filter((mini) => !mini.removed).length;
        return `${remainingHealth}/${maxHealth} HP (${active}/${minis.length} figures)`;
      }
      if (unit.currentHealth || unit.maxHealth) return `${unit.currentHealth || 0}/${unit.maxHealth || unit.currentHealth || 0}`;
      return "-";
    },

    miniMaxHealth(mini, unit) {
      return mini?.maxHealth || mini?.stats?.h || unit?.maxHealth || unit?.stats?.h || 1;
    },

    specialAbilityNames(source) {
      const abilities = source?.special || source?.specialAbilities || source?.catalogUnit?.special || [];
      return abilities
        .map((ability) => (typeof ability === "string" ? ability : ability?.name || ability?.ability || ""))
        .map((ability) => ability.trim())
        .filter(Boolean);
    },

    normalizedAbilityName(name) {
      return String(name || "").trim().replace(/\s+/g, " ").toLocaleLowerCase();
    },

    electedAttachedOfficer(unit) {
      return (unit?.minis || []).find((mini) => {
        if (!mini.isAttachment || !mini.isOfficer || mini.removed || mini.isTemporaryOfficer) return false;
        const role = this.miniRoleInfo(unit, mini);
        return role.commander || role.champion;
      }) || null;
    },

    effectiveActivationNumber(unit) {
      const officer = this.electedAttachedOfficer(unit);
      return officer?.stats?.a || unit?.activationNumber || "-";
    },

    assignedOfficerProfile(unit) {
      const officer = this.electedAttachedOfficer(unit);
      if (!officer) return null;
      const role = this.miniRoleInfo(unit, officer);
      const type = role.commander ? "Commander" : "Champion";
      const maximumHealth = this.miniMaxHealth(officer, unit);
      const race = officer.race || "";
      const nation = officer.nation || "";
      return {
        key: officer.key,
        name: officer.name || officer.catalogName || officer.key,
        type,
        stats: ["a", "m", "f", "s", "d", "cd", "h"].map((key) => ({
          label: key.toUpperCase(),
          value: officer.stats?.[key] || (key === "h" ? maximumHealth : "-"),
        })),
        health: `${officer.healthRemaining ?? maximumHealth}/${maximumHealth} HP`,
        origin: race && nation && race !== nation ? `${race} · ${nation}` : race || nation || "Unknown",
        special: this.specialAbilityNames(officer).join(", ") || "None",
        equipment: (officer.equipment || []).join(", ") || "None",
      };
    },

    unitCaptainName(unit) {
      const officer = this.electedAttachedOfficer(unit);
      if (!officer) return "";
      const role = this.miniRoleInfo(unit, officer);
      if (!role.commander && !role.champion) return "";
      return String(officer.name || "").trim();
    },

    unitFormationStatus(unit) {
      return `${this.unitActivatedThisRound(unit.id) ? "✓" : ""}${unit.broken ? "~" : ""}`;
    },

    miniRoleInfo(unit, mini) {
      const ownAbilities = this.specialAbilityNames(mini);
      const abilities = ownAbilities.length ? ownAbilities : (unit?.minis?.length === 1 ? this.specialAbilityNames(unit) : []);
      const normalized = abilities.map((ability) => this.normalizedAbilityName(ability));
      const champion = normalized.includes("champion");
      const commander = normalized.some((ability) => /^command\s*\(\s*\d+\s*\)$/.test(ability));
      const temporaryOfficer = Boolean(mini?.isTemporaryOfficer || mini?.temporaryOfficer);
      const officer = Boolean(mini?.isOfficer);
      const labels = [];
      if (champion) labels.push("champion");
      if (commander) labels.push("commander");
      if (temporaryOfficer) labels.push("temporary officer");
      else if (officer) labels.push("current officer");
      return { champion, commander, temporaryOfficer, officer, labels };
    },

    miniOfficerMarker(unit, mini) {
      const role = this.miniRoleInfo(unit, mini);
      if (role.commander) return "C";
      if (role.champion) return "H";
      if (role.officer) return "O";
      return "";
    },

    unitTags(unit) {
      const tags = (unit?.tags || [])
        .map((tag) => (typeof tag === "string" ? tag : tag?.label || tag?.name || tag?.id || ""))
        .map((tag) => tag.trim().toLocaleLowerCase())
        .filter(Boolean);
      if (unit?.poisoned) tags.push("poisoned");
      if (unit?.disordered) tags.push("disordered");
      if (this.unitHasOfficerPenalty(unit)) tags.push("dead-officer penalty");
      return [...new Set(tags)];
    },

    unitHasOfficerPenalty(unit) {
      return Number(unit?.officerDeaths || 0) > 0;
    },

    unitDetailStatus(unit) {
      if (!unit) return "-";
      const parts = [...this.unitTags(unit)];
      if (unit.broken) parts.push("broken");
      if (this.isEngagedUnit(unit.id)) parts.push("engaged");
      if (this.game?.currentActivation?.unitId === unit.id) parts.push("active");
      if (!unit.placed) parts.push("unplaced");
      return [...new Set(parts)].join(", ") || "ready";
    },

    unitDetailMeta(unit) {
      if (!unit) return "";
      const base = unit.base ? `${unit.base.widthMm}x${unit.base.depthMm}mm` : "unknown base";
      const officer = this.electedAttachedOfficer(unit);
      const activation = officer
        ? `${this.assignedOfficerProfile(unit).type} ${officer.name || officer.key} A ${this.effectiveActivationNumber(unit)}`
        : `base A ${this.effectiveActivationNumber(unit)}`;
      return `${unit.id} · ${base} · activation ${activation}`;
    },

    unitOfficerLabel(unit) {
      const officer = (unit?.minis || []).find((mini) => mini.isOfficer && !mini.removed);
      if (!officer) return this.unitHasOfficerPenalty(unit) ? "No current officer · die penalty active" : "No current officer";
      const role = this.miniRoleInfo(unit, officer);
      return `${officer.name || officer.key}${role.temporaryOfficer ? " · temporary" : ""}${this.unitHasOfficerPenalty(unit) ? " · die penalty active" : ""}`;
    },

    unitSpecialLabel(unit) {
      const abilities = new Set(this.specialAbilityNames(unit));
      for (const mini of unit?.minis || []) {
        for (const ability of this.specialAbilityNames(mini)) abilities.add(ability);
      }
      return [...abilities].join(", ") || "None";
    },



    miniAccessibleLabel(unit, mini) {
      const role = this.miniRoleInfo(unit, mini);
      let status = `figure ${mini.index}`;
      if (mini.isOfficer && role.temporaryOfficer) status = "temporary officer";
      else if (mini.isOfficer && role.commander) status = "elected commander";
      else if (mini.isOfficer && role.champion) status = "elected champion";
      else if (mini.isOfficer) status = "officer";
      else if (role.commander || role.champion) status = `${status}, ${role.commander ? "commander" : "champion"} character`;
      return `${mini.name || mini.key}, ${status}, ${mini.healthRemaining ?? this.miniMaxHealth(mini, unit)} health`;
    },

    movementLimitForUnit(unit) {
      return unit?.movementLimitMm || ((unit?.stats?.m || 0) * 25) || 100;
    },

    resetMoveDistanceForUnit(unit) {
      this.move.distanceMm = this.movementLimitForUnit(unit);
    },

    pendingCombatChoice() {
      return this.game?.pendingCombatChoice || null;
    },

    pendingChoice() {
      return this.game?.pendingChoice || null;
    },

    hasPendingChoice() {
      return Boolean(this.pendingChoice() || this.pendingCombatChoice());
    },

    clearActiveCommand() {
      this.activeCommand = null;
    },

    resetDiscorporatePoint() {
      const unit = this.currentActivationUnit();
      const point = unit?.placed ? this.unitWorldCenter(unit) : { x: this.battlemapWidth() / 2, y: this.battlemapHeight() / 2 };
      this.discorporate.x = Math.max(0, Math.min(this.battlemapWidth(), Math.round(point.x)));
      this.discorporate.y = Math.max(0, Math.min(this.battlemapHeight(), Math.round(point.y)));
    },

    discorporatePointIsValid(point = this.discorporate) {
      return Boolean(
        Number.isFinite(point?.x) &&
          Number.isFinite(point?.y) &&
          point.x >= 0 &&
          point.x <= this.battlemapWidth() &&
          point.y >= 0 &&
          point.y <= this.battlemapHeight(),
      );
    },

    legalAction(type) {
      return (this.legalActionDetails || []).find((action) => action.type === type) || null;
    },

    hasLegalAction(type) {
      return Boolean((this.legalActions || []).includes(type) || this.legalAction(type));
    },

    actionTargets(type) {
      const action = this.legalAction(type);
      if (type === "shoot") return action?.targets || action?.actionTargets || [];
      return action?.actionTargets || action?.targets || [];
    },

    actionTargetOptions(type) {
      const targets = this.actionTargets(type);
      if (!["shoot", "fire_breath"].includes(type)) return targets;
      return targets.flatMap((target) => {
        const indirect = { ...target, useIndirect: true };
        if (target.los?.indirect) return [indirect];
        const direct = { ...target, useIndirect: false };
        return target.canUseIndirect ? [direct, indirect] : [direct];
      });
    },

    canUseAction(type) {
      return Boolean(this.canAct() && this.hasLegalAction(type));
    },

    canShoot() {
      return Boolean(this.canUseAction("shoot") && this.actionTargets("shoot").length);
    },

    shootTargets() {
      return this.actionTargetOptions("shoot");
    },

    actionLabel(type) {
      const known = {
        about_face: "About Face",
        discorporate: "Discorporate",
        fire_breath: "Fire Breath",
        poisonous_breath: "Poisonous Breath",
        resolve_choice: "Resolve Choice",
      }[type];
      if (known) return known;
      return String(type || "")
        .split("_")
        .filter(Boolean)
        .map((word) => word[0].toLocaleUpperCase() + word.slice(1))
        .join(" ");
    },

    legalActionSummaries() {
      if (!this.canControlCurrentTurn()) return [];
      return (this.legalActionDetails || []).map((action) => {
        const targets = this.actionTargetOptions(action.type).map((target) => this.targetLabelForAction(action.type, target));
        const constraints = [];
        if (action.requiresPosition) constraints.push("choose a destination on the arena");
        if (action.maxDistanceMm) constraints.push(`maximum ${Math.round(action.maxDistanceMm)}mm`);
        if (action.minEnemyDistanceMm) constraints.push(`stay ${Math.round(action.minEnemyDistanceMm)}mm from enemies`);
        return { type: action.type, label: this.actionLabel(action.type), targets, constraints: constraints.join(" · ") };
      });
    },

    targetLabelForAction(type, target) {
      const unit = this.game?.units?.find((candidate) => candidate.id === (target.targetUnitId || target.unitId));
      const mode = ["shoot", "fire_breath"].includes(type) ? ` · ${target.useIndirect ? "indirect" : "direct"}` : "";
      const range = Number.isFinite(target.rangeMm) ? ` · ${Math.round(target.rangeMm)}mm` : "";
      const spotter = target.useIndirect && target.spotterUnitIds?.length ? ` · spotted by ${target.spotterUnitIds.join(", ")}` : "";
      return `${unit?.name || target.targetUnitId || target.unitId}${range}${mode}${spotter}`;
    },

    pendingChoiceOptionMeta(option) {
      const parts = [];
      if (option.targetUnitId) parts.push(`unit ${option.targetUnitId}`);
      if (option.targetMiniKey) parts.push(`figure ${option.targetMiniKey}`);
      if (option.dieIndex !== undefined) parts.push(`die ${option.dieIndex}`);
      if (option.value !== undefined) parts.push(`value ${option.value}`);
      return parts.join(" · ");
    },

    combatChoiceLabel(choice) {
      return {
        pushback_150: "Push up to 150mm",
        withdraw_25: "Withdraw 25mm",
        decline: "Decline",
      }[choice] || choice;
    },

    defaultCombatChoiceDistance(choice) {
      return choice === "pushback_150" ? 150 : 0;
    },

    canActivate() {
      return Boolean(
        this.game &&
          !this.historyStepLoading &&
          !this.isReadOnlyGame() &&
          !this.hasPendingChoice() &&
          !this.game.currentActivation &&
          this.canControlPlayer(this.game.activePlayer) &&
          this.selectedActivatableUnit(),
      );
    },

    canAct() {
      return Boolean(
        this.game?.currentActivation &&
          !this.historyStepLoading &&
          !this.isReadOnlyGame() &&
          !this.hasPendingChoice() &&
          this.canControlPlayer(this.game.currentActivation.playerId),
      );
    },

    isCommandActive(type, direction = "") {
      return this.activeCommand?.type === type && (!direction || this.activeCommand.direction === direction);
    },

    setActiveCommand(type, options = {}) {
      if (this.isCommandActive(type, options.direction || "")) {
        this.clearActiveCommand();
        this.renderArena();
        return;
      }
      if (!this.canAct()) {
        this.clearActiveCommand();
        this.renderArena();
        return;
      }
      if (type === "discorporate") this.resetDiscorporatePoint();
      this.activeCommand = { type, ...options };
      this.renderArena();
    },

    async skipActiveUnit() {
      await this.takeAction("skip");
    },

    selectedUnitLabel() {
      if (!this.game) return "";
      if (this.isSetupPhase()) {
        const unit = this.currentPlacementUnit();
        return unit ? `Player ${unit.playerId}: place ${unit.name}` : "Setup complete";
      }
      const unit = this.currentActivationUnit() || this.selectedActivatableUnit();
      return unit ? `${unit.name} (${unit.id})` : "No unit";
    },

    async selectUnit(unit) {
      if (!this.game) return;
      if (this.isSetupPhase()) {
        if (unit.placed) {
          this.selectedUnit = unit.id;
          this.selectedMini = "";
        }
        await this.renderArenaSoon();
        return;
      }
      if (this.game.currentActivation) {
        if (this.game.currentActivation.unitId === unit.id) {
          this.selectedUnit = unit.id;
        }
        if (this.game.currentActivation.unitId !== unit.id) {
          this.clearActiveCommand();
        }
        await this.renderArenaSoon();
        return;
      }
      if (unit.playerId === this.game.activePlayer && !unit.broken && this.unitHasActiveMinis(unit) && !this.unitActivatedThisRound(unit.id)) {
        this.selectedUnit = unit.id;
        this.selectedMini = "";
        this.clearActiveCommand();
      }
      await this.renderArenaSoon();
    },

    async selectMini(unit, mini) {
      if (!this.game) return;
      if (!this.game.currentActivation) {
        await this.selectUnit(unit);
        return;
      }
      if (this.game.currentActivation.unitId === unit.id) {
        this.selectedUnit = unit.id;
        this.selectedMini = mini.key;
      }
      await this.renderArenaSoon();
    },

    pivotAxisKey() {
      const unit = this.currentActivationUnit();
      if (!unit) return "";
      if (this.selectedMini && unit.minis.some((mini) => mini.key === this.selectedMini)) {
        return this.selectedMini;
      }
      return unit.minis.find((mini) => mini.isOfficer)?.key || "";
    },

    pivotAxisLabel() {
      const unit = this.currentActivationUnit();
      if (!unit) return "Pivot axis defaults to the officer after activation.";
      const axis = this.pivotAxisKey();
      const officer = unit.minis.find((mini) => mini.isOfficer)?.key;
      if (axis && axis !== officer) return `Pivot axis: ${axis}`;
      return `Pivot axis: officer ${officer || ""}`;
    },

    actionHistoryTitle(action, step = this.timelineStep(action)) {
      const labels = {
        place: "Placed",
        activate: "Activated",
        move: "Moved",
        pivot: "Pivoted",
        about_face: "Turned about",
        shoot: "Shot",
        skip: "Skipped",
        combat_pushback: "Resolved combat movement",
        resolve_choice: "Resolved choice",
        discorporate: "Discorporated",
        fire_breath: "Used Fire Breath",
        poisonous_breath: "Used Poisonous Breath",
      };
      const label = labels[action?.type] || this.actionLabel(action?.type || "action");
      const unit = this.game?.units?.find((candidate) => candidate.id === action?.unitId);
      const subject = unit?.name || action?.unitId || `Player ${action?.playerId || "?"}`;
      return `Step ${step}: ${label} — ${subject}`;
    },

    actionHistoryDetail(action) {
      const messages = Array.isArray(action?.messages) ? action.messages.filter((message) => typeof message === "string" && message.trim()) : [];
      if (messages.length) return messages.join(" ");
      const result = action?.result || {};
      if (action?.type === "activate" && Array.isArray(result.roll)) {
        return `Rolled ${result.roll.join(" and ")} against ${result.target}; activation ${result.success ? "succeeded" : "failed"}.`;
      }
      const movement = result.movement;
      if (movement?.distanceMm !== undefined) {
        return `Moved ${Math.round(movement.distanceMm)}mm${movement.status ? ` (${String(movement.status).replaceAll("_", " ")})` : ""}.`;
      }
      const attack = result.shooting || result.fireBreath || result.poisonousBreath;
      if (attack) {
        return `${attack.weapon || this.actionHistoryTitle(action).split(": ")[1]} targeted ${attack.targetUnitId || "an enemy"} for ${attack.hits || 0} hit(s).`;
      }
      return "Action completed.";
    },

    stagedResolutionLabel() {
      if (!this.game?.stagedResolution) return "";
      return `Staged resolution: ${JSON.stringify(this.game.stagedResolution)}`;
    },

    statusLine() {
      if (this.showLanding()) return "Choose how to begin";
      if (!this.game) return "Loading";
      if (this.isReadOnlyGame()) return `Read-only step ${this.viewStep} of ${this.currentStep}`;
      const waiting = this.waitingForPlayerMessage();
      if (waiting) return waiting;
      if (this.game.phase === "complete") {
        return this.game.winnerPlayerId ? `Game complete: player ${this.game.winnerPlayerId} wins` : "Game complete: draw";
      }
      if (this.isSetupPhase()) {
        const unit = this.currentPlacementUnit();
        return unit ? `Setup: player ${unit.playerId} placing ${unit.name}` : "Setup";
      }
      const pending = this.pendingChoice();
      if (pending) {
        return pending.prompt || `${this.actionLabel(pending.kind)} choice for player ${pending.playerId}`;
      }
      const choice = this.pendingCombatChoice();
      if (choice) {
        return `Combat choice: player ${choice.winningPlayerId}, ${choice.winningUnitId}`;
      }
      const activation = this.game.currentActivation;
      if (activation) {
        return `Round ${this.game.round}, player ${activation.playerId}, ${activation.actionsRemaining} action(s) remaining`;
      }
      return `Round ${this.game.round}, player ${this.game.activePlayer} to activate`;
    },

    gameplayBanner() {
      if (!this.game) return "";
      if (this.isReadOnlyGame()) return `Read-only Historical Step ${this.viewStep} of ${this.currentStep}`;
      const waiting = this.waitingForPlayerMessage();
      if (waiting) return waiting;
      if (this.game.phase === "complete") {
        return this.game.winnerPlayerId ? `Game Complete - Player ${this.game.winnerPlayerId} Wins` : "Game Complete - Draw";
      }
      const pending = this.pendingChoice();
      if (pending) {
        return `Player ${pending.playerId} - ${pending.prompt || this.actionLabel(pending.kind)}`;
      }
      const choice = this.pendingCombatChoice();
      if (choice) {
        return `Player ${choice.winningPlayerId} - Combat Choice`;
      }
      const activation = this.game.currentActivation;
      if (!activation) {
        return `Player ${this.game.activePlayer} - Activating`;
      }
      const total = this.activationActionTotal(activation);
      const current = Math.min(total, Math.max(1, total - activation.actionsRemaining + 1));
      const prefix = activation.success ? "Activation Succeeded" : "Simple Activation";
      return `${prefix} - Action ${current}/${total}`;
    },

    activationActionTotal(activation) {
      const activationRecord = [...(this.game?.actionHistory || [])]
        .reverse()
        .find((action) => action.type === "activate" && action.unitId === activation.unitId && action.round === this.game.round);
      if (!activation.success) return 1;
      if (activationRecord?.result?.wasDisordered && activationRecord?.result?.disorderCleared) return 1;
      return 2;
    },

    applyTimelineFromResponse(response) {
      const latestStateVersion = Number(response.stateVersion ?? response.game?.stateVersion);
      const sameGame = !this.game?.id || !response.game?.id || response.game.id === this.game.id;
      if (sameGame && Number.isFinite(latestStateVersion) && latestStateVersion < this.timelineStateVersion) return false;
      if (Object.prototype.hasOwnProperty.call(response, "accessRequired")) {
        this.gameAccessRequired = Boolean(response.accessRequired);
      } else if (response.game?.id && response.game.id !== this.game?.id) {
        this.gameAccessRequired = false;
      }
      if (response.playerId !== undefined && response.playerId !== null) {
        this.assignedPlayerId = Number(response.playerId);
        this.assignedPlayerGameId = response.game?.id || this.game?.id || "";
      } else if (response.game?.id && response.game.id !== this.game?.id) {
        this.assignedPlayerId = null;
        this.assignedPlayerGameId = "";
      }
      const nextTimeline = Array.isArray(response.timeline)
        ? response.timeline
        : (response.game?.actionHistory || []);
      this.timeline.splice(0, this.timeline.length, ...nextTimeline);
      const nextCurrentStep = Number(response.currentStep);
      this.currentStep = Number.isInteger(nextCurrentStep) && nextCurrentStep >= 0
        ? nextCurrentStep
        : this.timeline.length;
      if (Number.isFinite(latestStateVersion) && latestStateVersion >= 0) {
        this.timelineStateVersion = latestStateVersion;
      }
      return true;
    },

    applyAuthoritativeHistoryMetadata(response) {
      if (!this.game || response.game?.id !== this.game.id) return;
      this.game.selectedGameId = response.game.selectedGameId || "";
      this.game.parentGameId = response.game.parentGameId || "";
      this.game.forkStep = Number(response.game.forkStep) || 0;
      this.gameReadOnly = Boolean(response.readOnly || this.viewStep < this.currentStep);
    },

    async setGameFromResponse(response, options = {}) {
      const currentGameId = this.game?.id;
      const responseGameId = response.game?.id;
      if (currentGameId && responseGameId && responseGameId !== currentGameId && !options.allowGameChange) return false;
      if (!this.applyTimelineFromResponse(response)) return false;
      if (currentGameId && responseGameId && responseGameId !== currentGameId) {
        this.navigationGeneration += 1;
      }
      if (Object.prototype.hasOwnProperty.call(options, "preserveStepURL")) {
        this.preserveStepURL = Boolean(options.preserveStepURL);
      }
      if (Object.prototype.hasOwnProperty.call(options, "forkOriginView")) {
        this.forkOriginView = Boolean(options.forkOriginView);
      } else if (currentGameId && responseGameId && responseGameId !== currentGameId) {
        this.forkOriginView = false;
      }
      const responseViewStep = Number(response.viewStep);
      this.viewStep = Number.isInteger(responseViewStep) && responseViewStep >= 0
        ? responseViewStep
        : this.gameStep(response.game);
      this.gameReadOnly = Boolean(
        response.readOnly ||
        this.viewStep < this.currentStep ||
        (response.readOnly === undefined && options.readOnly),
      );
      this.legalActions.splice(0, this.legalActions.length, ...(response.legalActions || []));
      this.legalActionDetails.splice(0, this.legalActionDetails.length, ...(response.legalActionDetails || []));
      await this.setGame(response.game, options);
      await this.$nextTick();
      this.renderOverlays();
      this.startGameEvents();
      return true;
    },

    async setGame(game, options = {}) {
      const previousActivationUnitId = this.game?.currentActivation?.unitId || "";
      this.game = game;
      if (this.isReadOnlyGame() || !this.canControlCurrentTurn()) {
        this.placementPreview = null;
        this.clearActiveCommand();
      }
      if (options.syncURL !== false) {
        this.syncGameURL(game, { preserveStep: this.preserveStepURL });
      }
      this.ensureCameraForCurrentMap();
      const activationUnit = this.currentActivationUnit();
      if (activationUnit && activationUnit.id !== previousActivationUnitId) {
        this.resetMoveDistanceForUnit(activationUnit);
      }
      this.renderArena();
      if (this.isSetupPhase()) {
        if (options.resetSelection) this.selectedUnit = "";
        this.selectedMini = "";
        this.clearActiveCommand();
        await this.renderArenaSoon();
        return;
      }
      const selectedStillValid = this.game.units.some((unit) => unit.id === this.selectedUnit);
      const selectedCanActivate = this.selectedUnit && this.activatableUnits().some((unit) => unit.id === this.selectedUnit);
      if (options.resetSelection || !selectedStillValid || (!this.currentActivationUnit() && !selectedCanActivate)) {
        this.selectedUnit = this.currentActivationUnit()?.id || this.activatableUnits()[0]?.id || this.activePlayerUnit()?.id || "";
      }
      if (options.resetSelection || options.resetPivotAxis || !this.currentActivationUnit()) {
        this.selectedMini = "";
      }
      if (options.resetSelection || !this.currentActivationUnit() || this.hasPendingChoice()) {
        this.clearActiveCommand();
      }
      await this.renderArenaSoon();
    },

    async renderArenaSoon() {
      await this.$nextTick();
      await new Promise((resolve) => requestAnimationFrame(resolve));
      this.renderArena();
      window.setTimeout(() => this.renderArena(), 0);
    },

    arenaPoint(event) {
      const eventElement = event.currentTarget || event.target;
      const svg = eventElement.ownerSVGElement || eventElement;
      const point = svg.createSVGPoint();
      point.x = event.clientX;
      point.y = event.clientY;
      const transformed = point.matrixTransform(svg.getScreenCTM().inverse());
      return { x: transformed.x, y: transformed.y };
    },

    activeBattlemap() {
      return this.game?.battlemap || this.battlemaps.find((battlemap) => battlemap.id === this.setup.battlemapId) || { id: "default", widthMm: 760, heightMm: 520, terrains: [] };
    },

    battlemapWidth() {
      return this.activeBattlemap().widthMm || 760;
    },

    battlemapHeight() {
      return this.activeBattlemap().heightMm || 520;
    },

    arenaViewBox() {
      this.ensureCameraForCurrentMap();
      return `${this.camera.x} ${this.camera.y} ${this.camera.width} ${this.camera.height}`;
    },

    ensureCameraForCurrentMap() {
      const battlemap = this.activeBattlemap();
      const mapKey = `${battlemap.id || "custom"}:${battlemap.widthMm || 760}x${battlemap.heightMm || 520}`;
      if (this.cameraMapId !== mapKey || !this.camera.width || !this.camera.height) {
        this.cameraMapId = mapKey;
        this.fitCameraToMap();
        return;
      }
      this.clampCamera();
    },

    fitCameraToMap() {
      this.camera = { x: 0, y: 0, width: this.battlemapWidth(), height: this.battlemapHeight() };
      this.clampCamera();
    },

    zoomCamera(factor) {
      this.ensureCameraForCurrentMap();
      const centerX = this.camera.x + this.camera.width / 2;
      const centerY = this.camera.y + this.camera.height / 2;
      const mapWidth = this.battlemapWidth();
      const mapHeight = this.battlemapHeight();
      let nextWidth = this.camera.width * factor;
      let nextHeight = this.camera.height * factor;
      const minSide = Math.min(nextWidth, nextHeight);
      if (minSide < 200) {
        const correction = 200 / minSide;
        nextWidth *= correction;
        nextHeight *= correction;
      }
      nextWidth = Math.min(nextWidth, mapWidth);
      nextHeight = Math.min(nextHeight, mapHeight);
      this.camera = { x: centerX - nextWidth / 2, y: centerY - nextHeight / 2, width: nextWidth, height: nextHeight };
      this.clampCamera();
      this.renderArena();
    },

    arenaWheel(event) {
      this.zoomCamera(event.deltaY < 0 ? 0.9 : 1.1);
    },

    panCamera(dx, dy) {
      this.ensureCameraForCurrentMap();
      this.camera.x += this.camera.width * dx;
      this.camera.y += this.camera.height * dy;
      this.clampCamera();
      this.renderArena();
    },

    clampCamera() {
      const mapWidth = this.battlemapWidth();
      const mapHeight = this.battlemapHeight();
      this.camera.width = Math.min(Math.max(this.camera.width, 1), mapWidth);
      this.camera.height = Math.min(Math.max(this.camera.height, 1), mapHeight);
      this.camera.x = Math.max(0, Math.min(this.camera.x, mapWidth - this.camera.width));
      this.camera.y = Math.max(0, Math.min(this.camera.y, mapHeight - this.camera.height));
    },

    async arenaClicked(event) {
      const clickedUnit = event.target.closest("[data-unit]");
      const clickedControl = event.target.closest("[data-arena-control]");
      if (clickedControl) return;
      if (this.isReadOnlyGame()) {
        if (!clickedUnit) this.rejectReadOnlyAction();
        return;
      }
      if (!this.canControlCurrentTurn()) return;
      if (this.hasPendingChoice()) return;
      if (!this.isSetupPhase()) {
        if (clickedUnit) return;
        await this.handleActionMapClick(event);
        return;
      }
      if (clickedUnit && !clickedUnit.classList.contains("placement-preview")) return;
      const unit = this.currentPlacementUnit();
      if (!unit) return;
      const point = this.arenaPoint(event);
      const sameSpot =
        this.placementPreview?.unitId === unit.id &&
        Math.hypot(this.placementPreview.officerX - point.x, this.placementPreview.officerY - point.y) <= 24;
      const facingDeg = sameSpot ? (this.placementPreview.facingDeg + 15) % 360 : this.facingTowardArenaCenter(point.x, point.y);
      const officerX = sameSpot ? this.placementPreview.officerX : point.x;
      const officerY = sameSpot ? this.placementPreview.officerY : point.y;
      this.placementPreview = this.previewPlacement(unit, officerX, officerY, facingDeg);
      await this.renderArenaSoon();
    },

    async handleActionMapClick(event) {
      if (!this.canAct() || !this.activeCommand) return;
      const point = this.arenaPoint(event);
      if (this.activeCommand.type === "move") {
        await this.submitMoveAtPoint(point);
        return;
      }
      if (this.activeCommand.type === "pivot") {
        await this.submitPivotAtPoint(point);
        return;
      }
      if (this.activeCommand.type === "discorporate") {
        await this.submitDiscorporateAtPoint(point);
      }
    },

    previewPlacement(unit, officerX, officerY, facingDeg) {
      const officer = unit.minis.find((mini) => mini.isOfficer) || unit.minis[0];
      const center = this.rotatePoint(officer.relX + officer.widthMm / 2, officer.relY + officer.depthMm / 2, facingDeg);
      return {
        unitId: unit.id,
        officerX,
        officerY,
        x: officerX - center.x,
        y: officerY - center.y,
        facingDeg,
      };
    },

    facingTowardArenaCenter(x, y) {
      const centerX = this.battlemapWidth() / 2;
      const centerY = this.battlemapHeight() / 2;
      const deg = (Math.atan2(centerX - x, -(centerY - y)) * 180) / Math.PI;
      return ((Math.round(deg / 45) * 45) % 360 + 360) % 360;
    },

    rotatePoint(x, y, deg) {
      const rad = (deg * Math.PI) / 180;
      return { x: x * Math.cos(rad) - y * Math.sin(rad), y: x * Math.sin(rad) + y * Math.cos(rad) };
    },

    unitWorldPoint(unit, x, y) {
      const point = this.rotatePoint(x, y, unit.facingDeg || 0);
      return { x: unit.x + point.x, y: unit.y + point.y };
    },

    miniWorldCenter(unit, mini) {
      return this.unitWorldPoint(unit, mini.relX + mini.widthMm / 2, mini.relY + mini.depthMm / 2);
    },

    unitWorldBounds(unit) {
      const activeMinis = (unit.minis || []).filter((mini) => !mini.removed);
      if (activeMinis.length === 0) return { minX: unit.x || 0, minY: unit.y || 0, maxX: unit.x || 0, maxY: unit.y || 0 };
      const points = [];
      for (const mini of activeMinis) {
        points.push(this.unitWorldPoint(unit, mini.relX, mini.relY));
        points.push(this.unitWorldPoint(unit, mini.relX + mini.widthMm, mini.relY));
        points.push(this.unitWorldPoint(unit, mini.relX, mini.relY + mini.depthMm));
        points.push(this.unitWorldPoint(unit, mini.relX + mini.widthMm, mini.relY + mini.depthMm));
      }
      return points.reduce(
        (bounds, point) => ({
          minX: Math.min(bounds.minX, point.x),
          minY: Math.min(bounds.minY, point.y),
          maxX: Math.max(bounds.maxX, point.x),
          maxY: Math.max(bounds.maxY, point.y),
        }),
        { minX: Infinity, minY: Infinity, maxX: -Infinity, maxY: -Infinity },
      );
    },

    unitWorldCenter(unit) {
      const bounds = this.unitWorldBounds(unit);
      return { x: (bounds.minX + bounds.maxX) / 2, y: (bounds.minY + bounds.maxY) / 2 };
    },

    controlSize() {
      const visibleSide = Math.min(this.camera.width || this.battlemapWidth(), this.camera.height || this.battlemapHeight());
      return Math.max(18, Math.min(42, visibleSide * 0.06));
    },

    moveVector(unit, direction) {
      const sign = direction === "backward" ? -1 : 1;
      const rad = ((unit.facingDeg || 0) * Math.PI) / 180;
      return { x: Math.sin(rad) * sign, y: -Math.cos(rad) * sign };
    },

    maxMoveDistance(unit, direction) {
      const activation = this.game?.currentActivation;
      let limit = this.movementLimitForUnit(unit);
      if (direction === "backward") limit /= 2;
      if ((activation?.movesTaken || 0) > 0) limit /= 2;
      return Math.max(1, limit);
    },

    async submitMoveAtPoint(point, requestedDirection = "") {
      const unit = this.currentActivationUnit();
      if (!unit || !this.canAct() || this.activeCommand?.type !== "move") return;
      const start = this.unitWorldCenter(unit);
      const forwardVector = this.moveVector(unit, "forward");
      const forwardProjection = (point.x - start.x) * forwardVector.x + (point.y - start.y) * forwardVector.y;
      const direction = requestedDirection || this.activeCommand?.direction || (forwardProjection < 0 ? "backward" : "forward");
      const vector = direction === "forward" ? forwardVector : this.moveVector(unit, direction);
      const maxDistance = this.maxMoveDistance(unit, direction);
      const projected = requestedDirection || this.activeCommand?.direction ? (point.x - start.x) * vector.x + (point.y - start.y) * vector.y : Math.abs(forwardProjection);
      this.move.direction = direction;
      this.move.distanceMm = Math.max(1, Math.min(maxDistance, Math.round(projected)));
      await this.takeAction("move");
    },

    async submitPivotAtPoint(point) {
      const unit = this.currentActivationUnit();
      if (!unit) return;
      const axis = unit.minis.find((mini) => mini.key === this.pivotAxisKey()) || unit.minis.find((mini) => mini.isOfficer) || unit.minis[0];
      if (!axis) return;
      const origin = this.miniWorldCenter(unit, axis);
      const dx = point.x - origin.x;
      const dy = point.y - origin.y;
      if (Math.hypot(dx, dy) < 1) return;
      const facingDeg = ((Math.round((Math.atan2(dx, -dy) * 180) / Math.PI) % 360) + 360) % 360;
      const backwards = (unit.facingDeg + 180) % 360;
      if (this.angleDifference(facingDeg, backwards) <= 10) {
        await this.takeAction("about_face");
        return;
      }
      this.pivot.facingDeg = facingDeg;
      await this.takeAction("pivot");
    },

    angleDifference(a, b) {
      const diff = Math.abs((((a - b) % 360) + 540) % 360 - 180);
      return diff;
    },

    svgElement(name, attrs = {}) {
      const element = document.createElementNS("http://www.w3.org/2000/svg", name);
      for (const [key, value] of Object.entries(attrs)) {
        element.setAttribute(key, value);
      }
      return element;
    },

    fitSvgText(element, fullText, maxWidth, minimumFontSize) {
      if (!element || maxWidth <= 0) return;
      element.textContent = fullText;
      const measuredWidth = element.getComputedTextLength();
      if (measuredWidth <= maxWidth) return;

      const initialFontSize = Number.parseFloat(getComputedStyle(element).fontSize) || minimumFontSize;
      const fittedFontSize = Math.max(
        minimumFontSize,
        Math.floor((initialFontSize * maxWidth / measuredWidth) * 10) / 10,
      );
      element.style.fontSize = `${fittedFontSize}px`;
      if (element.getComputedTextLength() <= maxWidth) return;

      let low = 0;
      let high = fullText.length;
      while (low < high) {
        const middle = Math.ceil((low + high) / 2);
        element.textContent = `${fullText.slice(0, middle).trimEnd()}…`;
        if (element.getComputedTextLength() <= maxWidth) low = middle;
        else high = middle - 1;
      }
      element.textContent = low > 0 ? `${fullText.slice(0, low).trimEnd()}…` : "…";
    },

    renderArena() {
      this.renderTerrain();
      const root = this.$refs.units;
      if (!root) return;
      root.replaceChildren();
      const ns = "http://www.w3.org/2000/svg";
      const combatChoice = this.pendingCombatChoice();
      const engagedUnits = new Set();
      for (const engagement of this.game?.engagements || []) {
        if (!engagement.active) continue;
        engagedUnits.add(engagement.attackerUnitId);
        engagedUnits.add(engagement.defenderUnitId);
      }
      const units = (this.game?.units || []).filter((unit) => (unit.placed || unit.broken) && this.unitHasActiveMinis(unit));
      if (this.isSetupPhase() && this.placementPreview) {
        const previewUnit = this.currentPlacementUnit();
        if (previewUnit) {
          units.push({ ...previewUnit, x: this.placementPreview.x, y: this.placementPreview.y, facingDeg: this.placementPreview.facingDeg, placed: true, preview: true });
        }
      }
      for (const unit of units) {
        const isActiveUnit = this.game?.currentActivation?.unitId === unit.id;
        const isSelectedUnit = unit.id === this.selectedUnit;
        const isSelectedForActivation = !this.game?.currentActivation && isSelectedUnit && unit.playerId === this.game.activePlayer && !this.unitActivatedThisRound(unit.id);
        const pivotAxis = isActiveUnit ? this.pivotAxisKey() : "";
        const isEngaged = engagedUnits.has(unit.id);
        const isWinner = combatChoice?.winningUnitId === unit.id;
        const isLoser = combatChoice?.losingUnitId === unit.id;
        const tags = this.unitTags(unit);
        const captainName = this.unitCaptainName(unit);
        const captainType = this.assignedOfficerProfile(unit)?.type?.toLocaleLowerCase() || "";
        const status = this.unitFormationStatus(unit);
        const unitClasses = ["unit"];
        if (unit.preview) unitClasses.push("placement-preview");
        if (unit.broken) unitClasses.push("broken");
        if (isEngaged) unitClasses.push("engaged");
        if (tags.includes("disordered")) unitClasses.push("disordered");
        if (tags.includes("poisoned")) unitClasses.push("poisoned");
        if (this.unitHasOfficerPenalty(unit)) unitClasses.push("officer-penalty");
        if (isWinner) unitClasses.push("pending-winner");
        if (isLoser) unitClasses.push("pending-loser");
        const group = document.createElementNS(ns, "g");
        group.setAttribute("transform", `translate(${unit.x} ${unit.y}) rotate(${unit.facingDeg})`);
        group.setAttribute("data-unit", unit.id);
        group.setAttribute("class", unitClasses.join(" "));
        group.setAttribute("role", "group");
        const accessibleStatus = [
          `${unit.name}, player ${unit.playerId}`,
          captainName ? `${captainType} ${captainName}` : "",
          this.unitDetailStatus(unit),
          status.includes("✓") ? "activated" : "",
        ].filter(Boolean).join(", ");
        group.setAttribute("aria-label", accessibleStatus);
        const isInteractive = !unit.preview && !unit.broken;
        if (!isInteractive) {
          group.setAttribute("pointer-events", "none");
        }
        if (isInteractive) {
          group.addEventListener("click", () => {
            void this.selectUnit(unit);
          });
        }

        const bounds = this.localUnitBounds(unit);
        const formationClasses = ["formation-footprint", `p${unit.playerId}`];
        if (isActiveUnit || isSelectedForActivation) formationClasses.push("active");
        if (isSelectedUnit) formationClasses.push("selected");
        const footprint = this.svgElement("rect", {
          x: bounds.minX,
          y: bounds.minY,
          width: bounds.maxX - bounds.minX,
          height: bounds.maxY - bounds.minY,
          rx: 2,
          class: formationClasses.join(" "),
          "aria-hidden": "true",
        });
        group.appendChild(footprint);

        for (const mini of unit.minis) {
          if (mini.removed) continue;
          const role = this.miniRoleInfo(unit, mini);
          const officerMarker = this.miniOfficerMarker(unit, mini);
          const miniGroup = document.createElementNS(ns, "g");
          miniGroup.setAttribute("transform", `translate(${mini.relX} ${mini.relY})`);
          miniGroup.setAttribute("class", "mini-group");
          miniGroup.setAttribute("aria-label", this.miniAccessibleLabel(unit, mini));
          if (isInteractive) {
            miniGroup.setAttribute("role", "button");
            miniGroup.setAttribute("tabindex", "0");
            const select = (event) => {
              event.stopPropagation();
              void this.selectMini(unit, mini);
            };
            miniGroup.addEventListener("click", select);
            miniGroup.addEventListener("keydown", (event) => {
              if (event.key !== "Enter" && event.key !== " ") return;
              event.preventDefault();
              select(event);
            });
          }
          const title = document.createElementNS(ns, "title");
          title.textContent = this.miniAccessibleLabel(unit, mini);
          miniGroup.appendChild(title);

          const classes = ["mini", `p${unit.playerId}`];
          if (isActiveUnit || isSelectedForActivation) classes.push("active");
          if (isSelectedUnit) classes.push("selected-unit");
          if (isActiveUnit && mini.key === pivotAxis) classes.push("pivot-axis");
          if (role.champion) classes.push("champion");
          if (role.commander) classes.push("commander");
          if (role.officer) classes.push("current-officer");
          if (role.temporaryOfficer) classes.push("temporary-officer");
          const rect = document.createElementNS(ns, "rect");
          rect.setAttribute("width", mini.widthMm);
          rect.setAttribute("height", mini.depthMm);
          rect.setAttribute("class", classes.join(" "));
          miniGroup.appendChild(rect);

          const centerX = mini.widthMm / 2;
          const centerY = mini.depthMm / 2;
          const miniSize = Math.min(mini.widthMm, mini.depthMm);
          const facingHalfWidth = Math.min(2.5, miniSize * 0.1);
          const facingTipY = Math.min(2, mini.depthMm * 0.08);
          const facingTailY = facingTipY + Math.min(3, mini.depthMm * 0.12);
          const facing = this.svgElement("path", {
            d: `M ${centerX - facingHalfWidth} ${facingTailY} L ${centerX} ${facingTipY} L ${centerX + facingHalfWidth} ${facingTailY}`,
            class: "mini-facing",
            "aria-hidden": "true",
          });
          miniGroup.appendChild(facing);

          if (role.temporaryOfficer) {
            const temporaryOfficer = this.svgElement("text", {
              x: centerX,
              y: centerY,
              class: `mini-role-marker temporary-officer p${unit.playerId}`,
              "aria-hidden": "true",
            });
            temporaryOfficer.textContent = "+";
            miniGroup.appendChild(temporaryOfficer);
          } else if (role.commander || role.champion) {
            const markerRadius = Math.min(4, miniSize * 0.16);
            const diamond = this.svgElement("polygon", {
              points: `${centerX},${centerY - markerRadius} ${centerX + markerRadius},${centerY} ${centerX},${centerY + markerRadius} ${centerX - markerRadius},${centerY}`,
              class: `mini-role-marker ${role.commander ? "commander" : "champion"} p${unit.playerId}`,
              "aria-hidden": "true",
            });
            miniGroup.appendChild(diamond);
          } else if (role.officer) {
            const markerHalfWidth = Math.min(5, miniSize * 0.2);
            const markerHeight = Math.min(3, miniSize * 0.12);
            const officer = this.svgElement("path", {
              d: `M ${centerX - markerHalfWidth} ${centerY + markerHeight} L ${centerX} ${centerY - markerHeight} L ${centerX + markerHalfWidth} ${centerY + markerHeight}`,
              class: `mini-role-marker officer p${unit.playerId}`,
              "aria-hidden": "true",
            });
            miniGroup.appendChild(officer);
          }
          group.appendChild(miniGroup);
        }
        const formationWidth = Math.max(1, bounds.maxX - bounds.minX);
        const labelWidth = Math.min(this.battlemapWidth(), Math.max(72, formationWidth));
        const labelHeight = captainName ? 26 : 16;
        const labelCenterX = bounds.minX + formationWidth / 2;
        const desiredLabelY = bounds.maxY + 4 + labelHeight / 2;
        const desiredLabelWorld = this.unitWorldPoint(unit, labelCenterX, desiredLabelY);
        const clampedLabelWorld = {
          x: Math.max(labelWidth / 2, Math.min(this.battlemapWidth() - labelWidth / 2, desiredLabelWorld.x)),
          y: Math.max(labelHeight / 2, Math.min(this.battlemapHeight() - labelHeight / 2, desiredLabelWorld.y)),
        };
        const labelCorrection = this.rotatePoint(
          clampedLabelWorld.x - desiredLabelWorld.x,
          clampedLabelWorld.y - desiredLabelWorld.y,
          -(unit.facingDeg || 0),
        );
        const labelAnchorX = labelCenterX + labelCorrection.x;
        const labelAnchorY = desiredLabelY + labelCorrection.y;
        const labelDescription = [
          unit.name,
          captainName ? `${captainType} ${captainName}` : "",
          status.includes("✓") ? "activated" : "",
          status.includes("~") ? "broken" : "",
        ].filter(Boolean).join(", ");
        const label = this.svgElement("g", {
          class: "unit-label",
          transform: `translate(${labelAnchorX} ${labelAnchorY}) rotate(${-(unit.facingDeg || 0)})`,
          "aria-hidden": "true",
        });
        const labelTitle = this.svgElement("title");
        labelTitle.textContent = labelDescription;
        label.appendChild(labelTitle);

        const labelViewport = this.svgElement("svg", {
          x: -labelWidth / 2,
          y: -labelHeight / 2,
          width: labelWidth,
          height: labelHeight,
          viewBox: `0 0 ${labelWidth} ${labelHeight}`,
          overflow: "hidden",
        });
        labelViewport.appendChild(this.svgElement("rect", {
          width: labelWidth,
          height: labelHeight,
          rx: 2,
          class: "unit-label-background",
        }));
        labelViewport.appendChild(this.svgElement("rect", {
          width: Math.min(3, labelWidth),
          height: labelHeight,
          class: `unit-label-stripe p${unit.playerId}`,
        }));

        const textX = Math.min(6, Math.max(1, labelWidth / 4));
        const statusReserve = status ? Math.min(13, labelWidth / 3) : 0;
        const nameWidth = Math.max(1, labelWidth - textX - 3 - statusReserve);
        const nameText = this.svgElement("text", {
          x: textX,
          y: captainName ? 10.5 : 11,
          class: "unit-label-name",
        });
        nameText.textContent = unit.name;
        labelViewport.appendChild(nameText);

        const captainWidth = Math.max(1, labelWidth - textX - 3);
        let captainText = null;
        if (captainName) {
          captainText = this.svgElement("text", {
            x: textX,
            y: 21,
            class: "unit-label-captain",
          });
          captainText.textContent = captainName;
          labelViewport.appendChild(captainText);
        }

        if (status) {
          const statusText = this.svgElement("text", {
            x: labelWidth - 3,
            y: 11,
            "text-anchor": "end",
            class: "unit-label-status",
          });
          statusText.textContent = status;
          labelViewport.appendChild(statusText);
        }
        label.appendChild(labelViewport);
        group.appendChild(label);
        root.appendChild(group);
        this.fitSvgText(nameText, unit.name, nameWidth, 7);
        if (captainText) this.fitSvgText(captainText, captainName, captainWidth, 6.5);
      }
      this.renderOverlays();
    },

    renderOverlays() {
      const root = document.querySelector('[x-ref="overlays"]');
      if (!root) return;
      root.replaceChildren();
      if (!this.game || this.isReadOnlyGame() || this.isSetupPhase() || !this.canControlCurrentTurn()) return;
      if (this.pendingChoice()) return;
      if (this.pendingCombatChoice()) {
        this.renderCombatChoiceOverlay(root);
        return;
      }
      if (this.canActivate()) {
        const unit = this.selectedActivatableUnit();
        if (unit?.placed) {
          const position = this.controlRowPosition(unit, 1);
          this.appendArenaControl(root, position.x, position.y, "+", unit.playerId, () => void this.activate(), "Activate unit");
        }
        return;
      }
      const unit = this.currentActivationUnit();
      if (!unit?.placed || !this.canAct()) return;
      const controls = [];
      if (this.hasLegalAction("move")) controls.push({ label: ">", title: "Move", type: "move" });
      if (this.hasLegalAction("pivot") || this.hasLegalAction("about_face")) controls.push({ label: "*", title: "Pivot or about face", type: "pivot" });
      if (this.canShoot()) controls.push({ label: "x", title: "Shoot", type: "shoot" });
      if (this.hasLegalAction("discorporate")) controls.push({ label: "D", title: "Discorporate: choose destination", type: "discorporate" });
      if (this.actionTargets("fire_breath").length) controls.push({ label: "F", title: "Fire Breath", type: "fire_breath" });
      if (this.actionTargets("poisonous_breath").length) controls.push({ label: "P", title: "Poisonous Breath", type: "poisonous_breath" });
      if (this.hasLegalAction("skip")) controls.push({ label: "~", title: "Skip", type: "skip" });
      const positions = this.controlRowPositions(unit, controls.length);
      controls.forEach((control, index) => {
        const onClick = control.type === "skip" ? () => void this.skipActiveUnit() : () => this.setActiveCommand(control.type);
        this.appendArenaControl(root, positions[index].x, positions[index].y, control.label, unit.playerId, onClick, control.title, this.isCommandActive(control.type));
      });
      if (this.activeCommand?.type === "move") {
        this.appendMoveArrow(root, unit, "forward");
        this.appendMoveArrow(root, unit, "backward");
      }
      if (this.activeCommand?.type === "pivot") {
        this.appendPivotStar(root, unit);
      }
      if (this.activeCommand?.type === "shoot") {
        this.appendActionTargets(root, "shoot", (target) => void this.shootTarget(target));
      }
      if (["fire_breath", "poisonous_breath"].includes(this.activeCommand?.type)) {
        this.appendActionTargets(root, this.activeCommand.type, (target) => void this.submitTargetedCommand(target));
      }
    },

    controlRowPosition(unit, count) {
      return this.controlRowPositions(unit, count)[0];
    },

    controlRowPositions(unit, count) {
      const bounds = this.unitWorldBounds(unit);
      const size = this.controlSize();
      const gap = size * 0.22;
      const totalWidth = count * size + (count - 1) * gap;
      const startX = (bounds.minX + bounds.maxX) / 2 - totalWidth / 2 + size / 2;
      const y = bounds.maxY + size * 0.85;
      return Array.from({ length: count }, (_, index) => ({ x: startX + index * (size + gap), y }));
    },

    appendArenaControl(root, x, y, label, playerId, onClick, title, active = false) {
      const size = this.controlSize();
      const group = this.svgElement("g", {
        class: `arena-control p${playerId}${active ? " active" : ""}`,
        "data-arena-control": label,
        transform: `translate(${x} ${y})`,
        role: "button",
        tabindex: "0",
        "aria-label": title,
      });
      const activate = (event) => {
        event.stopPropagation();
        onClick();
      };
      group.addEventListener("click", activate);
      group.addEventListener("keydown", (event) => {
        if (event.key !== "Enter" && event.key !== " ") return;
        event.preventDefault();
        activate(event);
      });
      group.appendChild(this.svgElement("title")).textContent = title;
      group.appendChild(this.svgElement("rect", { x: -size / 2, y: -size / 2, width: size, height: size, rx: size * 0.16, ry: size * 0.16 }));
      const text = this.svgElement("text", { x: 0, y: size * 0.13, "text-anchor": "middle", class: "arena-control-label" });
      text.textContent = label;
      group.appendChild(text);
      root.appendChild(group);
    },

    appendMoveArrow(root, unit, direction) {
      const start = this.unitWorldCenter(unit);
      const vector = this.moveVector(unit, direction);
      const distance = this.maxMoveDistance(unit, direction);
      const end = { x: start.x + vector.x * distance, y: start.y + vector.y * distance };
      const group = this.svgElement("g", { class: `move-arrow p${unit.playerId}`, "data-arena-control": `move-${direction}` });
      group.addEventListener("click", (event) => {
        event.stopPropagation();
        void this.submitMoveAtPoint(this.arenaPoint(event), direction);
      });
      group.appendChild(this.svgElement("title")).textContent = direction === "backward" ? "Move backward" : "Move forward";
      group.appendChild(this.svgElement("line", { class: "move-arrow-hit", x1: start.x, y1: start.y, x2: end.x, y2: end.y }));
      group.appendChild(this.svgElement("line", { x1: start.x, y1: start.y, x2: end.x, y2: end.y }));
      const head = this.controlSize() * 0.35;
      const angle = Math.atan2(vector.y, vector.x);
      const left = { x: end.x - Math.cos(angle - Math.PI / 6) * head, y: end.y - Math.sin(angle - Math.PI / 6) * head };
      const right = { x: end.x - Math.cos(angle + Math.PI / 6) * head, y: end.y - Math.sin(angle + Math.PI / 6) * head };
      group.appendChild(this.svgElement("path", { d: `M ${end.x} ${end.y} L ${left.x} ${left.y} L ${right.x} ${right.y} Z` }));
      root.appendChild(group);
    },

    appendPivotStar(root, unit) {
      const axis = unit.minis.find((mini) => mini.key === this.pivotAxisKey()) || unit.minis.find((mini) => mini.isOfficer) || unit.minis[0];
      if (!axis) return;
      const center = this.miniWorldCenter(unit, axis);
      const size = this.controlSize() * 0.38;
      const star = this.svgElement("text", { x: center.x, y: center.y + size * 0.32, "text-anchor": "middle", class: "pivot-star" });
      star.textContent = "*";
      root.appendChild(star);
    },

    appendActionTargets(root, type, onSelect) {
      const size = this.controlSize();
      const targets = this.actionTargetOptions(type);
      for (const [index, target] of targets.entries()) {
        const targetUnitId = target.targetUnitId || target.unitId;
        const center = target.center || this.unitWorldCenter((this.game?.units || []).find((unit) => unit.id === targetUnitId) || {});
        const sameUnitBefore = targets.slice(0, index).filter((candidate) => (candidate.targetUnitId || candidate.unitId) === targetUnitId).length;
        const offset = sameUnitBefore * size * 0.72;
        const title = `${this.actionLabel(type)}: ${this.targetLabelForAction(type, target)}`;
        const group = this.svgElement("g", {
          class: `shoot-target${target.useIndirect ? " indirect" : ""}`,
          "data-arena-control": `${type}-${targetUnitId}-${target.useIndirect ? "indirect" : "direct"}`,
          transform: `translate(${center.x + offset} ${center.y})`,
          role: "button",
          tabindex: "0",
          "aria-label": title,
        });
        const activate = (event) => {
          event.stopPropagation();
          onSelect(target);
        };
        group.addEventListener("click", activate);
        group.addEventListener("keydown", (event) => {
          if (event.key !== "Enter" && event.key !== " ") return;
          event.preventDefault();
          activate(event);
        });
        group.appendChild(this.svgElement("title")).textContent = title;
        group.appendChild(this.svgElement("circle", { r: size * 0.42 }));
        group.appendChild(this.svgElement("line", { x1: -size * 0.62, y1: 0, x2: size * 0.62, y2: 0 }));
        group.appendChild(this.svgElement("line", { x1: 0, y1: -size * 0.62, x2: 0, y2: size * 0.62 }));
        root.appendChild(group);
      }
    },

    renderCombatChoiceOverlay(root) {
      const choice = this.pendingCombatChoice();
      if (!choice) return;
      const unit = this.game?.units?.find((candidate) => candidate.id === choice.winningUnitId);
      if (!unit?.placed) return;
      this.appendCombatChoiceLine(root, unit, choice);
      if ((choice.choices || []).includes("decline")) {
        const position = this.controlRowPosition(unit, 1);
        this.appendArenaControl(root, position.x, position.y, "x", unit.playerId, () => void this.resolveCombatChoice("decline"), "Decline pushback");
      }
    },

    appendCombatChoiceLine(root, unit, choice) {
      const start = this.unitWorldCenter(unit);
      const vector = this.combatChoiceVector(choice, unit);
      const forwardChoice = (choice.choices || []).includes("pushback_150") ? "pushback_150" : "";
      const backwardChoice = (choice.choices || []).includes("withdraw_25") ? "withdraw_25" : "";
      if (forwardChoice) {
        const end = { x: start.x + vector.x * 150, y: start.y + vector.y * 150 };
        this.appendCombatChoiceSegment(root, unit, start, end, forwardChoice, "Push losing unit up to 150mm", true, 150);
      }
      if (backwardChoice) {
        const end = { x: start.x - vector.x * 25, y: start.y - vector.y * 25 };
        this.appendCombatChoiceSegment(root, unit, start, end, backwardChoice, "Withdraw winning unit 25mm", false, 0);
      }
    },

    appendCombatChoiceSegment(root, unit, start, end, combatChoice, title, arrowHead, maxDistance) {
      const group = this.svgElement("g", { class: `combat-choice-line p${unit.playerId}`, "data-arena-control": combatChoice });
      group.addEventListener("click", (event) => {
        event.stopPropagation();
        void this.resolveCombatChoice(combatChoice, maxDistance > 0 ? this.combatChoiceDistanceAtPoint(this.arenaPoint(event), start, end, maxDistance) : 0);
      });
      group.appendChild(this.svgElement("title")).textContent = title;
      group.appendChild(this.svgElement("line", { class: "move-arrow-hit", x1: start.x, y1: start.y, x2: end.x, y2: end.y }));
      group.appendChild(this.svgElement("line", { x1: start.x, y1: start.y, x2: end.x, y2: end.y }));
      if (arrowHead) {
        const head = this.controlSize() * 0.35;
        const angle = Math.atan2(end.y - start.y, end.x - start.x);
        const left = { x: end.x - Math.cos(angle - Math.PI / 6) * head, y: end.y - Math.sin(angle - Math.PI / 6) * head };
        const right = { x: end.x - Math.cos(angle + Math.PI / 6) * head, y: end.y - Math.sin(angle + Math.PI / 6) * head };
        group.appendChild(this.svgElement("path", { d: `M ${end.x} ${end.y} L ${left.x} ${left.y} L ${right.x} ${right.y} Z` }));
      }
      root.appendChild(group);
    },

    combatChoiceDistanceAtPoint(point, start, end, maxDistance) {
      const dx = end.x - start.x;
      const dy = end.y - start.y;
      const length = Math.hypot(dx, dy);
      if (length <= 0) return 1;
      const projection = ((point.x - start.x) * dx + (point.y - start.y) * dy) / length;
      return Math.max(1, Math.min(maxDistance, Math.round(projection)));
    },

    combatChoiceVector(choice, unit) {
      return this.moveVector(unit, "forward");
    },

    isEngagedUnit(unitId) {
      return Boolean((this.game?.engagements || []).some((engagement) => engagement.active && (engagement.attackerUnitId === unitId || engagement.defenderUnitId === unitId)));
    },

    localUnitBounds(unit) {
      const activeMinis = (unit.minis || []).filter((mini) => !mini.removed);
      if (activeMinis.length === 0) return { minX: 0, minY: 0, maxX: 0, maxY: 0 };
      return activeMinis.reduce(
        (bounds, mini) => ({
          minX: Math.min(bounds.minX, mini.relX),
          minY: Math.min(bounds.minY, mini.relY),
          maxX: Math.max(bounds.maxX, mini.relX + mini.widthMm),
          maxY: Math.max(bounds.maxY, mini.relY + mini.depthMm),
        }),
        { minX: Infinity, minY: Infinity, maxX: -Infinity, maxY: -Infinity },
      );
    },

    renderTerrain() {
      const root = this.$refs.terrain;
      if (!root) return;
      root.replaceChildren();
      const ns = "http://www.w3.org/2000/svg";
      for (const terrain of this.activeBattlemap().terrains || []) {
        if (terrain.shape !== "rect") continue;
        const rect = document.createElementNS(ns, "rect");
        rect.setAttribute("x", terrain.x);
        rect.setAttribute("y", terrain.y);
        rect.setAttribute("width", terrain.width);
        rect.setAttribute("height", terrain.height);
        rect.setAttribute("class", `terrain ${terrain.type}`);
        const title = document.createElementNS(ns, "title");
        title.textContent = `${terrain.label || terrain.type}: ${terrain.type} terrain`;
        rect.appendChild(title);
        root.appendChild(rect);

        const label = document.createElementNS(ns, "text");
        label.setAttribute("x", terrain.x + terrain.width / 2);
        label.setAttribute("y", terrain.y + terrain.height / 2 + 4);
        label.setAttribute("text-anchor", "middle");
        label.setAttribute("class", `terrain-label ${terrain.type}`);
        label.textContent = terrain.label;
        root.appendChild(label);
      }
    },
  };
}

function createArmiesManager() {
  let rosterMutationQueue = Promise.resolve();
  return {
    mode: "template",
    selectedId: "",
    selected: null,
    templates: [],
    armies: [],
    catalogUnits: [],
    filterOptions: { nations: [], terrains: [] },
    filters: { nation: "", terrain: "" },
    messages: [],
    joiningUnitId: "",
    templateJSONBusy: "",
    officerAssignmentPending: false,
    selectionGeneration: 0,

    selectedContext() {
      return { generation: this.selectionGeneration, mode: this.mode, id: this.selected?.id || "" };
    },

    selectedContextIsCurrent(context) {
      return Boolean(
        context?.id &&
        context.generation === this.selectionGeneration &&
        context.mode === this.mode &&
        context.id === this.selected?.id
      );
    },

    applySelectedResponse(response, context) {
      if (!this.selectedContextIsCurrent(context)) return false;
      if (response.ok) this.selected = context.mode === "template" ? response.template : response.army;
      this.syncSelectedListSummary();
      if (context.mode === "template" && this.selected) this.updateTemplateURL(this.selected.name);
      return true;
    },

    async initArmies() {
      await Promise.all([this.loadFilters(), this.loadCatalog(), this.loadTemplates(), this.loadArmies()]);
      const template = this.templateFromURL();
      if (template) await this.selectTemplate(template.id);
      else if (this.templates[0]) await this.selectTemplate(this.templates[0].id);
      else if (this.armies[0]) await this.selectArmy(this.armies[0].id);
    },

    async api(path, options = {}) {
      const request = async () => {
        const response = await fetch(path, { headers: { "Content-Type": "application/json" }, ...options });
        return await response.json();
      };
      if (String(options.method || "GET").toUpperCase() === "GET") return await request();
      const pending = rosterMutationQueue.then(request, request);
      rosterMutationQueue = pending.then(
        () => undefined,
        () => undefined,
      );
      return await pending;
    },

    apiFeedback(payload) {
      return [
        ...(Array.isArray(payload?.messages) ? payload.messages : []),
        ...(Array.isArray(payload?.errors) ? payload.errors : []),
      ]
        .filter((message) => typeof message === "string" && message.trim())
        .map((message) => message.trim());
    },

    async readJSONResponse(response) {
      try {
        return await response.json();
      } catch {
        return null;
      }
    },

    templateJSONFilename(response) {
      const disposition = response.headers.get("Content-Disposition") || "";
      const encodedMatch = disposition.match(/filename\*\s*=\s*(?:UTF-8'')?([^;]+)/i);
      const filenameMatch = disposition.match(/filename\s*=\s*(?:"([^"]+)"|([^;]+))/i);
      let filename = encodedMatch?.[1] || filenameMatch?.[1] || filenameMatch?.[2] || "";
      filename = filename.trim().replace(/^["']|["']$/g, "");
      try {
        filename = decodeURIComponent(filename);
      } catch {
        filename = "";
      }
      filename = (filename.split(/[\\/]/).pop() || "")
        .replace(/[\u0000-\u001f\u007f]/g, "")
        .replace(/[<>:"|?*]/g, "-")
        .trim();
      if (!filename) {
        const stem = String(this.selected?.name || "army-template")
          .normalize("NFKD")
          .replace(/[\u0300-\u036f]/g, "")
          .toLocaleLowerCase()
          .replace(/[^a-z0-9]+/g, "-")
          .replace(/^-+|-+$/g, "");
        filename = `${stem || "army-template"}.json`;
      } else if (!filename.toLocaleLowerCase().endsWith(".json")) {
        filename += ".json";
      }
      return filename;
    },

    chooseTemplateJSONFile() {
      if (!this.selected || this.mode !== "template" || this.templateJSONBusy) return false;
      this.$refs.templateJSONFile?.click();
      return true;
    },

    async saveTemplateJSON() {
      if (!this.selected || this.mode !== "template" || this.templateJSONBusy) return false;
      const template = this.selected;
      this.templateJSONBusy = "save";
      this.messages = [];
      try {
        const response = await fetch(`/api/army-templates/${encodeURIComponent(template.id)}/export`, {
          headers: { Accept: "application/json" },
        });
        if (!response.ok) {
          const payload = await this.readJSONResponse(response);
          const status = response.status ? ` (HTTP ${response.status})` : "";
          this.messages = this.apiFeedback(payload);
          if (!this.messages.length) this.messages = [`Could not save ${template.name} as JSON${status}.`];
          return false;
        }

        const filename = this.templateJSONFilename(response);
        const blob = await response.blob();
        const objectURL = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = objectURL;
        link.download = filename;
        link.hidden = true;
        try {
          document.body.appendChild(link);
          link.click();
        } finally {
          link.remove();
          URL.revokeObjectURL(objectURL);
        }
        this.messages = [`Saved ${template.name} as ${filename}.`];
        return true;
      } catch (error) {
        const detail = error instanceof Error && error.message ? `: ${error.message}` : "";
        this.messages = [`Could not save ${template.name} as JSON${detail}.`];
        return false;
      } finally {
        this.templateJSONBusy = "";
      }
    },

    async loadTemplateJSON(event) {
      const input = event?.target;
      const file = input?.files?.[0];
      if (!file) return false;
      if (!this.selected || this.mode !== "template" || this.templateJSONBusy) {
        input.value = "";
        return false;
      }

      const fileLabel = file.name || "selected file";
      const generation = this.selectionGeneration;
      this.templateJSONBusy = "load";
      this.messages = [];
      try {
        let portableDocument;
        try {
          portableDocument = JSON.parse(await file.text());
        } catch {
          this.messages = [`${fileLabel} is not valid JSON. Choose a JSON file exported from an army template.`];
          return false;
        }

        const response = await fetch("/api/army-templates/import", {
          method: "POST",
          headers: { Accept: "application/json", "Content-Type": "application/json" },
          body: JSON.stringify(portableDocument),
        });
        const payload = await this.readJSONResponse(response);
        if (!response.ok || !payload?.ok || !payload?.template?.id) {
          const status = response.status ? ` (HTTP ${response.status})` : "";
          this.messages = this.apiFeedback(payload);
          if (!this.messages.length) this.messages = [`Could not load ${fileLabel}${status}.`];
          return false;
        }

        await this.loadTemplates();
        if (generation !== this.selectionGeneration) return false;
        await this.selectTemplate(payload.template.id);
        if (this.mode !== "template" || this.selectedId !== payload.template.id) {
          this.messages = [`Imported ${payload.template.name || fileLabel}, but could not select the new template.`];
          return false;
        }
        this.messages = [
          `Loaded ${this.selected.name} from ${fileLabel}.`,
          ...this.apiFeedback(payload),
        ];
        return true;
      } catch (error) {
        const detail = error instanceof Error && error.message ? `: ${error.message}` : "";
        this.messages = [`Could not load ${fileLabel}${detail}.`];
        return false;
      } finally {
        this.templateJSONBusy = "";
        input.value = "";
      }
    },

    async loadFilters() {
      const response = await this.api("/api/catalog/filters");
      if (response.ok) this.filterOptions = response.filters;
    },

    async loadCatalog() {
      const params = new URLSearchParams();
      if (this.filters.nation) params.set("nation", this.filters.nation);
      if (this.filters.terrain) params.set("terrain", this.filters.terrain);
      const response = await this.api(`/api/catalog/units?${params.toString()}`);
      if (response.ok) this.catalogUnits = response.units || [];
    },

    async loadTemplates() {
      const response = await this.api("/api/army-templates");
      if (response.ok) this.templates = response.templates || [];
    },

    async loadArmies() {
      const response = await this.api("/api/armies");
      if (response.ok) this.armies = response.armies || [];
    },

    async createTemplate() {
      const generation = this.selectionGeneration;
      const response = await this.api("/api/army-templates", { method: "POST", body: JSON.stringify({ name: "New Template", targetPoints: 1000 }) });
      await this.loadTemplates();
      if (response.ok && generation === this.selectionGeneration) await this.selectTemplate(response.template.id);
      if (generation !== this.selectionGeneration && this.selected?.id !== response.template?.id) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async createArmy() {
      const generation = this.selectionGeneration;
      const response = await this.api("/api/armies", { method: "POST", body: JSON.stringify({ name: "New Army", targetPoints: 1000 }) });
      await this.loadArmies();
      if (response.ok && generation === this.selectionGeneration) await this.selectArmy(response.army.id);
      if (generation !== this.selectionGeneration && this.selected?.id !== response.army?.id) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async createArmyFromSelected() {
      if (!this.selected || this.mode !== "template") return;
      const context = this.selectedContext();
      const response = await this.api("/api/armies/from-template", {
        method: "POST",
        body: JSON.stringify({ templateId: context.id, name: this.selected.name }),
      });
      await this.loadArmies();
      if (response.ok && this.selectedContextIsCurrent(context)) await this.selectArmy(response.army.id);
      if (!this.selectedContextIsCurrent(context) && this.selected?.id !== response.army?.id) return;
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async selectTemplate(id) {
      const generation = ++this.selectionGeneration;
      const response = await this.api(`/api/army-templates/${id}`);
      if (response.ok && generation === this.selectionGeneration) {
        this.mode = "template";
        this.selectedId = id;
        this.selected = response.template;
        this.joiningUnitId = "";
        this.updateTemplateURL(this.selected.name);
      }
    },

    async selectArmy(id) {
      const generation = ++this.selectionGeneration;
      const response = await this.api(`/api/armies/${id}`);
      if (response.ok && generation === this.selectionGeneration) {
        this.mode = "army";
        this.selectedId = id;
        this.selected = response.army;
        this.joiningUnitId = "";
        this.clearTemplateURL();
      }
    },

    async saveSelectedMeta() {
      if (!this.selected) return;
      const context = this.selectedContext();
      this.syncSelectedListSummary();
      const path = context.mode === "template" ? `/api/army-templates/${context.id}` : `/api/armies/${context.id}`;
      const response = await this.api(path, {
        method: "PATCH",
        body: JSON.stringify({ name: this.selected.name, targetPoints: this.selected.targetPoints }),
      });
      if (!this.applySelectedResponse(response, context)) return;
      await Promise.all([this.loadTemplates(), this.loadArmies()]);
    },

    async addUnit(unit) {
      if (!this.selected) {
        await this.createTemplate();
      }
      const context = this.selectedContext();
      if (!context.id) return;
      const path = context.mode === "template" ? `/api/army-templates/${context.id}/units` : `/api/armies/${context.id}/units`;
      const response = await this.api(path, {
        method: "POST",
        body: JSON.stringify({
          catalogUnitId: unit.id,
          moniker: unit.unitName,
          miniCount: this.attachmentKind({ catalogUnit: unit }) ? 1 : undefined,
        }),
      });
      if (!this.applySelectedResponse(response, context)) return;
      await Promise.all([this.loadTemplates(), this.loadArmies()]);
      this.messages = [...(response.messages || []), ...(response.errors || [])];
    },

    async saveLine(line, confirmation = "") {
      const context = this.selectedContext();
      if (!context.id) return;
      this.syncSelectedListSummary();
      const path =
        context.mode === "template"
          ? `/api/army-templates/${context.id}/units/${line.id}`
          : `/api/armies/${context.id}/units/${line.id}`;
      const response = await this.api(path, {
        method: "PATCH",
        body: JSON.stringify({
          moniker: context.mode === "template" ? line.defaultMoniker : line.moniker,
          miniCount: line.miniCount,
          currentHealth: line.currentHealth,
          attachedToUnitId: line.attachedToUnitId || null,
        }),
      });
      if (!this.applySelectedResponse(response, context)) return;
      await Promise.all([this.loadTemplates(), this.loadArmies()]);
      this.messages = [...(response.ok && confirmation ? [confirmation] : []), ...(response.messages || []), ...(response.errors || [])];
    },

    syncSelectedListSummary() {
      if (!this.selected) return;
      const list = this.mode === "template" ? this.templates : this.armies;
      const item = list.find((entry) => entry.id === this.selected.id);
      if (!item) return;
      item.name = this.selected.name;
      item.targetPoints = this.selected.targetPoints;
      item.totalPoints = this.entityPoints(this.selected);
    },

    templateFromURL() {
      const name = new URLSearchParams(window.location.search).get("template");
      if (!name) return null;
      const normalized = name.trim().toLocaleLowerCase();
      return this.templates.find((template) => template.name.trim().toLocaleLowerCase() === normalized) || null;
    },

    updateTemplateURL(name) {
      const url = new URL(window.location.href);
      url.searchParams.set("template", name);
      window.history.replaceState({}, "", url);
    },

    clearTemplateURL() {
      const url = new URL(window.location.href);
      url.searchParams.delete("template");
      window.history.replaceState({}, "", url);
    },

    async removeLine(line) {
      const context = this.selectedContext();
      if (!context.id) return;
      const path =
        context.mode === "template"
          ? `/api/army-templates/${context.id}/units/${line.id}`
          : `/api/armies/${context.id}/units/${line.id}`;
      const response = await this.api(path, { method: "DELETE" });
      if (!this.applySelectedResponse(response, context)) return;
      await Promise.all([this.loadTemplates(), this.loadArmies()]);
    },

    pointsLine() {
      if (!this.selected) return "";
      const target = this.selected.targetPoints || 0;
      const total = this.entityPoints(this.selected);
      return total === target ? `${total}/${target} points` : `${total}/${target} points - total differs from target`;
    },

    linePoints(line) {
      return (line.catalogUnit?.pts || 0) * (line.miniCount || 0);
    },

    lineAbilities(line) {
      return (line?.catalogUnit?.special || [])
        .map((ability) => (typeof ability === "string" ? ability : ability?.name || ""))
        .map((ability) => ability.trim().replace(/\s+/g, " ").toLocaleLowerCase())
        .filter(Boolean);
    },

    attachmentKind(line) {
      const abilities = this.lineAbilities(line);
      if (abilities.some((ability) => /^command\s*\(\s*\d+\s*\)$/.test(ability))) return "Commander";
      if (abilities.includes("champion")) return "Champion";
      return "";
    },

    attachmentParentOptions(line) {
      const kind = this.attachmentKind(line);
      if (!kind) return [];
      const units = this.selected?.units || [];
      return units.filter((candidate) => {
        if (candidate.id === line.id || candidate.attachedToUnitId || this.attachmentKind(candidate)) return false;
        if (units.some((officer) => officer.id !== line.id && officer.attachedToUnitId === candidate.id)) return false;
        const maxFigures = this.lineMaxFigures(candidate);
        if (!maxFigures || Number(candidate.miniCount || 0) + 1 > maxFigures) return false;
        if (kind === "Commander") return true;
        const candidateRace = candidate.catalogUnit?.race || candidate.catalogUnit?.nation;
        const attachmentRace = line.catalogUnit?.race || line.catalogUnit?.nation;
        return String(candidateRace || "").toLocaleLowerCase() === String(attachmentRace || "").toLocaleLowerCase();
      });
    },

    toggleJoinUnit(line) {
      if (!this.attachmentKind(line) || line.attachedToUnitId) return;
      this.joiningUnitId = this.joiningUnitId === line.id ? "" : line.id;
    },

    async joinUnit(line, parent) {
      if (this.officerAssignmentPending) return;
      if (!this.attachmentParentOptions(line).some((candidate) => candidate.id === parent.id)) {
        this.messages = [`${this.lineDisplayName(parent)} is no longer eligible for an officer.`];
        return;
      }
      this.joiningUnitId = "";
      await this.assignOfficer(line, parent.id, `${this.lineDisplayName(line)} joined ${this.lineDisplayName(parent)} as its officer.`);
    },

    async leaveUnit(line) {
      if (this.officerAssignmentPending) return;
      const parent = (this.selected?.units || []).find((candidate) => candidate.id === line.attachedToUnitId);
      this.joiningUnitId = "";
      const parentName = parent ? this.lineDisplayName(parent) : "its unit";
      await this.assignOfficer(line, null, `${this.lineDisplayName(line)} left ${parentName} and is now standalone.`);
    },

    async assignOfficer(line, attachedToUnitId, confirmation) {
      const context = this.selectedContext();
      if (!context.id) return;
      this.officerAssignmentPending = true;
      try {
        const path =
          context.mode === "template"
            ? `/api/army-templates/${context.id}/units/${line.id}`
            : `/api/armies/${context.id}/units/${line.id}`;
        const response = await this.api(path, {
          method: "PATCH",
          body: JSON.stringify({
            moniker: context.mode === "template" ? line.defaultMoniker : line.moniker,
            miniCount: 1,
            currentHealth: line.currentHealth,
            attachedToUnitId,
          }),
        });
        if (!this.applySelectedResponse(response, context)) return;
        await Promise.all([this.loadTemplates(), this.loadArmies()]);
        if (!this.selectedContextIsCurrent(context)) return;
        this.messages = [...(response.ok && confirmation ? [confirmation] : []), ...(response.messages || []), ...(response.errors || [])];
      } finally {
        this.officerAssignmentPending = false;
      }
    },

    rosterDisplayGroups() {
      const units = this.selected?.units || [];
      const officersByParent = new Map();
      for (const officer of units) {
        if (officer.attachedToUnitId && units.some((candidate) => candidate.id === officer.attachedToUnitId)) {
          officersByParent.set(officer.attachedToUnitId, officer);
        }
      }
      const groupedOfficerIds = new Set([...officersByParent.values()].map((officer) => officer.id));
      return units
        .filter((line) => !groupedOfficerIds.has(line.id))
        .map((parent) => {
          const officer = officersByParent.get(parent.id) || null;
          return {
            id: officer ? `unit-${parent.id}-officer-${officer.id}` : `unit-${parent.id}`,
            parent,
            officer,
          };
        });
    },

    lineMaxFigures(line) {
      let width = Number(line?.catalogUnit?.baseWidthMm || 0);
      let depth = Number(line?.catalogUnit?.baseDepthMm || 0);
      if (!width || !depth) {
        const dimensions = String(line?.catalogUnit?.base || "").match(/(\d+)\D+(\d+)/);
        width = Number(dimensions?.[1] || 0);
        depth = Number(dimensions?.[2] || 0);
      }
      return {
        "25x25": 20,
        "25x50": 10,
        "50x50": 3,
        "50x100": 1,
        "100x50": 1,
      }[`${width}x${depth}`] || 0;
    },

    lineDisplayName(line) {
      const moniker = this.mode === "template" ? line.defaultMoniker : line.moniker;
      return moniker?.trim() || line.catalogUnit?.unitName || line.id;
    },

    attachmentStatusLabel(line) {
      if (!this.attachmentKind(line)) return "";
      if (!line.attachedToUnitId) return "Standalone unit";
      const parent = (this.selected?.units || []).find((candidate) => candidate.id === line.attachedToUnitId);
      return parent ? `Attached to ${this.lineDisplayName(parent)} (${parent.id})` : `Attached to unavailable line ${line.attachedToUnitId}`;
    },

    lineCountLabel(line) {
      const count = Number(line.miniCount || 0);
      const noun = count === 1 ? "figure" : "figures";
      return line.attachedToUnitId ? `${count} attached ${noun}` : `${count} ${noun}`;
    },

    entityPoints(entity, kind = "") {
      if (!entity) return 0;
      if (entity.units) {
        return entity.units.reduce((total, line) => total + this.linePoints(line), 0);
      }
      if (this.selected && entity !== this.selected && entity.id === this.selected.id && (!kind || this.mode === kind)) {
        return this.entityPoints(this.selected);
      }
      return entity.totalPoints || 0;
    },

    statusLine() {
      if (!this.selected) return "Create a template or roster to begin.";
      return `${this.selected.name}: ${this.pointsLine()}`;
    },
  };
}

window.miniswar = createMiniswarApp;
window.armiesManager = createArmiesManager;
document.addEventListener("alpine:init", () => {
  window.Alpine.data("miniswar", createMiniswarApp);
  window.Alpine.data("armiesManager", createArmiesManager);
});
