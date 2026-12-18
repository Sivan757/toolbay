#!/usr/bin/env node
import { parseArgs, readCliVersion } from '../src/args.mjs';
import { COMMAND_HANDLERS } from '../src/commands/index.mjs';
import { loadConfig, normalizeServerURL } from '../src/config.mjs';
import { printHelp, printStackHelp } from '../src/help.mjs';

export async function runCLI(argv = process.argv.slice(2)) {
  const { positionals, flags } = parseArgs(argv);
  const cmd = positionals[0];

  if (!cmd && (flags.version || flags.v)) {
    console.log(await readCliVersion());
    return;
  }
  if (!cmd || flags.help || flags.h) {
    if (cmd === 'stack') {
      printStackHelp();
    } else {
      printHelp();
    }
    return;
  }

  const handler = COMMAND_HANDLERS[cmd];
  if (!handler) {
    throw new Error(`Unknown command "${cmd}". Run "toolbay --help" for usage.`);
  }

  const cfg = await loadConfig();
  const server = normalizeServerURL(flags.server || cfg.server);
  await handler({ cmd, positionals, flags, cfg, server });
}

runCLI().catch((err) => {
  console.error(`Error: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(1);
});
