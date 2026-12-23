"use client";

/**
 * 侧板的内容: 头部 (封面、类型、缺什么、标题) · 四个数 · 画质 · 标签 / 简介 / 资料 · 谁看过 · 在主站打开。
 * ⭐ 私密作品隐藏着时, 能认出它是哪一部的都不显示: 标题、封面、标签、简介、资料。数字、画质与谁看过照常。
 */
import Link from "next/link";
import { ExternalLink, Pencil } from "lucide-react";
import type { AdminWork, AdminWorkDetail } from "@/api/v2/generated/model";
import { Button, buttonClass, useMediaTypeLabel } from "@/components/desk";
import { workHref } from "@/components/shell/routes";
import { worksHref } from "../adminPath";
import { adminTypeName, durationText, formatCount } from "../format";
import { OpenUserLink } from "../OpenWorkLink";
import { QualitySection } from "../quality/QualitySection";
import { usePrivateDisplay } from "../shell/privateDisplay";
import { MissingTag, TypeTag } from "../TypeTag";
import tag from "../TypeTag.module.css";
import { When } from "../When";
import { hiddenName, useHidden } from "../workName";
import { WorkThumb } from "../WorkThumb";
import s from "./Sheet.module.css";

const COVER_BOX = { width: 150, height: 177 };

export function WorkDetails({ detail, onEdit }: { detail: AdminWorkDetail; onEdit: () => void }) {
  const { work } = detail;
  const typeLabel = useMediaTypeLabel();
  const hidden = useHidden()(work.private);
  const type = adminTypeName(work.mediaType, typeLabel);
  return (
    <>
      <div className={s.head}>
        <WorkThumb mediaType={work.mediaType} coverUrl={work.coverUrl} hidden={hidden} box={COVER_BOX} className={s.cover} />
        <div>
          <div className={s.tags}>
            <TypeTag mediaType={work.mediaType} isPrivate={work.private} />
            <MissingTag missing={work.missing} />
          </div>
          <h2>{hidden ? hiddenName(work.mediaId) : work.title}</h2>
          <p>{hidden ? `${type} · 私密空间` : work.subtitle}</p>
        </div>
      </div>

      <dl className={s.stats}>
        <Stat label="观看人数" value={work.viewers === undefined ? "—" : formatCount(work.viewers)} />
        <Stat label="收藏" value={formatCount(work.favorites)} />
        <Stat label="观看时长" value={work.watchedSeconds > 0 ? durationText(work.watchedSeconds) : "—"} />
        <Stat label="最近进度" value={detail.lastProgressPercent === undefined ? "—" : `${detail.lastProgressPercent}%`} />
      </dl>

      {detail.quality && <QualitySection work={work} quality={detail.quality} />}

      <div className={s.heading}>
        <h3>资料</h3>
        <Button size="sm" onClick={onEdit}>
          <Pencil aria-hidden />
          改资料
        </Button>
      </div>
      {hidden ? <HiddenNote /> : <Metadata detail={detail} />}

      <h3>谁看过</h3>
      <Watches detail={detail} type={type} />

      <div className={s.actions}>
        <a href={workHref(work.mediaType, work.mediaId)} target="_blank" rel="noreferrer" className={buttonClass({ variant: "pri", size: "sm" })}>
          <ExternalLink aria-hidden />
          在主站打开
        </a>
      </div>
    </>
  );
}

const Stat = ({ label, value }: { label: string; value: string }) => (
  <div>
    <dt>{label}</dt>
    <dd>{value}</dd>
  </div>
);

function HiddenNote() {
  const toggle = usePrivateDisplay((st) => st.toggle);
  return (
    <div className={s.hidden}>
      <p>私密作品的标题、封面、标签、简介和资料已隐藏。</p>
      <Button size="sm" onClick={toggle}>
        显示私密作品
      </Button>
    </div>
  );
}

function Metadata({ detail: { work, tags, description, facts } }: { detail: AdminWorkDetail }) {
  return (
    <>
      {tags && (
        <div className={s.tags}>
          {tags.map((t) => (
            <Link key={t.id} href={worksHref({ type: work.mediaType, tag: t.id })} className={`${tag.tag} ${s.tagLink}`}>
              {t.name}
            </Link>
          ))}
          {tags.length === 0 && <NoTags work={work} />}
        </div>
      )}
      {description && <p className={s.description}>{description}</p>}
      <dl className={s.facts}>
        {facts.map((f) => (
          <div key={f.label}>
            <dt>{f.label}</dt>
            <dd>{f.value}</dd>
          </div>
        ))}
      </dl>
    </>
  );
}

/** 不算缺标签的 (喊麦) 只说没有, 不标成要补 */
const NoTags = ({ work }: { work: AdminWork }) => <span className={work.missing.includes("tags") ? `${tag.tag} ${tag.warn}` : tag.fine}>没有标签</span>;

function Watches({ detail: { work, recentWatches, generatedAt }, type }: { detail: AdminWorkDetail; type: string }) {
  if (recentWatches.length === 0) {
    if (work.viewers === undefined) return <p className={s.note}>{type}不记观看。</p>;
    return <p className={s.note}>{work.viewers > 0 ? "有人看过，但那时还没有逐次的观看记录。" : "还没有人看过。"}</p>;
  }
  return (
    <ul className={s.watches}>
      {recentWatches.map((w) => (
        <li key={`${w.userId ?? w.userName}:${w.watchedAt}`}>
          <i aria-hidden>{[...w.userName][0]?.toUpperCase()}</i>
          <div>
            <b>
              <OpenUserLink userId={w.userId}>{w.userName || "已注销的账号"}</OpenUserLink>
            </b>
            <small>
              <When at={w.watchedAt} now={generatedAt} />
              {w.sessions > 1 && `，分 ${formatCount(w.sessions)} 次`}
            </small>
          </div>
          <span>{durationText(w.seconds)}</span>
        </li>
      ))}
    </ul>
  );
}
