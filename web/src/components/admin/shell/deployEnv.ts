/**
 * 这份网页是给哪个环境构建的 —— 构建时烙进来 (NEXT_PUBLIC_DEPLOY_ENV), ⛔ 不按域名猜。
 * 取值由 next.config.ts 校验: 没传或不认识, 构建直接失败。
 */
export type DeployEnv = "prod" | "dev" | "local";

const DEPLOY_ENV = process.env.NEXT_PUBLIC_DEPLOY_ENV as DeployEnv;

const TEXT: Record<DeployEnv, { name: string; tag: string; hint: string }> = {
  prod: { name: "生产环境", tag: "生产", hint: "改动立刻影响真实用户" },
  dev: { name: "dev 环境", tag: "dev", hint: "随便改，不影响线上" },
  local: { name: "本地", tag: "本地", hint: "连的是本地启动的后端" },
};

export const deployEnv = { key: DEPLOY_ENV, ...TEXT[DEPLOY_ENV] };
