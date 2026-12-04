import { config } from '@dotenvx/dotenvx';

export const baseEnv =
  config({
    path: `${import.meta.dirname}/../../../../.env`,
  }).parsed ?? {};

export const dynamicEnvValues = {
  CEB_NODE_ENV: baseEnv.CEB_DEV === 'true' ? 'development' : 'production',
  HN_PRODUCT_NAME: process.env.HN_EDITION?.trim().toLowerCase() === 'tormentnexus'
    ? 'TormentNexus'
    : 'HyperNexus',
} as const;
