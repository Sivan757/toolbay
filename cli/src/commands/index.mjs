import { authCommands } from './auth.mjs';
import { appsCommands } from './apps.mjs';
import { settingsCommands } from './settings.mjs';
import { telemetryCommands } from './telemetry.mjs';
import { dataCommands } from './data.mjs';
import { integrationsCommands } from './integrations.mjs';
import { jobsCommands } from './jobs.mjs';
import { functionsCommands } from './functions.mjs';
import { workflowsCommands } from './workflows.mjs';
import { workspacesCommands } from './workspaces.mjs';
import { platformCommands } from './platform.mjs';
import { initCommands } from './init.mjs';

export const COMMAND_HANDLERS = Object.freeze({
  ...authCommands,
  ...initCommands,
  ...appsCommands,
  ...settingsCommands,
  ...telemetryCommands,
  ...dataCommands,
  ...integrationsCommands,
  ...jobsCommands,
  ...functionsCommands,
  ...workflowsCommands,
  ...workspacesCommands,
  ...platformCommands,
});
