import { authCommands } from './auth.mjs';
import { appsCommands } from './apps.mjs';
import { settingsCommands } from './settings.mjs';
import { telemetryCommands } from './telemetry.mjs';
import { dataCommands } from './data.mjs';
import { integrationsCommands } from './integrations.mjs';
import { workspacesCommands } from './workspaces.mjs';
import { platformCommands } from './platform.mjs';

export const COMMAND_HANDLERS = Object.freeze({
  ...authCommands,
  ...appsCommands,
  ...settingsCommands,
  ...telemetryCommands,
  ...dataCommands,
  ...integrationsCommands,
  ...workspacesCommands,
  ...platformCommands,
});
