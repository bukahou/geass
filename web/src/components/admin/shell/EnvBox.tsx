/** 环境标识: 现在是生产还是 dev。生产绿点, 其余黄底, 免得看错地方。 */
import { cn } from "@/components/desk/cn";
import { deployEnv } from "./deployEnv";
import s from "./AdminShell.module.css";

export function EnvBox() {
  return (
    <div className={cn(s.env, deployEnv.key !== "prod" && s.notProd)} title={deployEnv.name}>
      <i aria-hidden />
      <div>
        <b>{deployEnv.name}</b>
        {deployEnv.hint}
      </div>
    </div>
  );
}

/** 窄屏顶栏站名旁的小标 */
export function EnvTag() {
  return <span className={cn(s.envTag, deployEnv.key !== "prod" && s.notProd)}>{deployEnv.tag}</span>;
}
