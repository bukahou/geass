/**
 * 一部作品在自己哪几张片单里 —— 作品页的「加入片单」按钮与它的面板共用一份 (头图与播放器下面那一行也是同一份)。
 *
 * ⭐ 一次请求取全 (GET /me/collections 带上这部作品, 每张手建片单说在不在里面); 自动片单 (在追 / 收藏) 不能手动增删, 不列。
 * ⭐ 点一行立刻变, 写不成再改回; 同一行连着点只有最后一次算数 (见 api/core/latestWrite)。
 * ⚠️ 面板开着时可能在后台重取: 重取期间这里改过的行, 以这里的为准。
 */
import { create } from "zustand";
import { isNotFound } from "@/api/core/error";
import { latestWrite, type LatestWrite } from "@/api/core/latestWrite";
import { addCollectionItem, createCollection, listCollections, removeCollectionItem } from "@/api/v2/generated/me/me";
import type { Collection, MediaType } from "@/api/v2/generated/model";

export interface CollectionRow {
  id: number;
  name: string;
  /** 除了这部作品还有几件 */
  others: number;
  /** 这部作品在不在里面 */
  has: boolean;
  /** 小图 */
  covers: string[];
}

export const rowCount = (r: CollectionRow): number => r.others + (r.has ? 1 : 0);

export interface CollectionRequests {
  list: () => Promise<Collection[]>;
  create: (name: string) => Promise<Collection>;
  add: (collectionId: number) => Promise<unknown>;
  remove: (collectionId: number) => Promise<unknown>;
}

/** 点一行的结果。gone = 这张片单已经被别处删掉 */
export type ToggleOutcome = "added" | "removed" | "gone" | "failed";
/** 当场新建的结果。createdOnly = 片单建好了, 作品没加进去 */
export type CreateOutcome = "added" | "createdOnly" | "failed";

export interface CollectionsState {
  status: "idle" | "loading" | "loaded" | "failed";
  rows: CollectionRow[];
}

/** 多久以内取过的直接用 (打开面板时) */
const FRESH_MS = 30_000;

/** 面板里的小图最多几张 */
const COVERS = 2;

interface Pending {
  write: LatestWrite<boolean>;
  changedAt: number;
  /** 最近一次点这一行的人要的结果 */
  done?: (outcome: ToggleOutcome) => void;
  /** 当场新建在等的结果。与 done 分开: 还没加完就被点了一下时, 两边都要有下文 */
  created?: (outcome: ToggleOutcome) => void;
}

function rowOf(c: Collection): CollectionRow {
  const has = !!c.containsMedia;
  return {
    id: c.id,
    name: c.name,
    others: Math.max(0, c.itemCount - (has ? 1 : 0)),
    has,
    covers: (c.previewCards ?? []).map((x) => x.backdropUrl || x.coverUrl).filter(Boolean).slice(0, COVERS),
  };
}

export function createWorkCollections(requests: CollectionRequests, now: () => number = Date.now) {
  const store = create<CollectionsState>()(() => ({ status: "idle", rows: [] }));
  const pending = new Map<number, Pending>();
  // 每次改动加一的计数, 用来分「请求发出去」与「在这里改动」谁先谁后
  let clock = 0;
  let loadedAt = 0;
  let loading: Promise<void> | null = null;

  const rowById = (id: number) => store.getState().rows.find((r) => r.id === id);
  const patch = (id: number, change: Partial<CollectionRow>) => store.setState((st) => ({ rows: st.rows.map((r) => (r.id === id ? { ...r, ...change } : r)) }));
  const drop = (id: number) => store.setState((st) => ({ rows: st.rows.filter((r) => r.id !== id) }));

  function pendingOf(id: number, has: boolean): Pending {
    const have = pending.get(id);
    if (have) return have;
    const finish = (outcome: ToggleOutcome) => {
      p.done?.(outcome);
      p.created?.(outcome);
      p.created = undefined;
    };
    const p: Pending = {
      changedAt: 0,
      write: latestWrite(has, (on) => (on ? requests.add(id) : requests.remove(id)), {
        saved: (on) => {
          p.changedAt = ++clock;
          finish(on ? "added" : "removed");
        },
        failed: (back, error) => {
          p.changedAt = ++clock;
          const gone = isNotFound(error);
          if (gone) drop(id);
          else patch(id, { has: back });
          finish(gone ? "gone" : "failed");
        },
      }),
    };
    pending.set(id, p);
    return p;
  }

  /** 收下刚取到的; readAt 之后在这里改过的行保留这里的 */
  function accept(list: Collection[], readAt: number) {
    const mine = store.getState().rows;
    const newer = (id: number) => {
      const p = pending.get(id);
      return !!p && (p.write.busy() || p.changedAt > readAt);
    };
    const fetched = list.filter((c) => c.kind === "manual").map((c) => {
      const row = rowOf(c);
      const local = mine.find((r) => r.id === c.id);
      if (local && newer(c.id)) return { ...row, others: local.others, has: local.has };
      pending.get(c.id)?.write.sync(row.has);
      return row;
    });
    // 取的途中才建好的片单, 这一份里还没有
    const added = mine.filter((r) => newer(r.id) && !fetched.some((x) => x.id === r.id));
    store.setState({ status: "loaded", rows: [...added, ...fetched] });
  }

  function load(): Promise<void> {
    if (loading) return loading;
    const readAt = clock;
    if (store.getState().status !== "loaded") store.setState({ status: "loading" });
    loading = requests
      .list()
      .then((list) => {
        loadedAt = now();
        accept(list, readAt);
      })
      .catch(() => {
        // 手里已经有一份就接着用
        if (store.getState().status !== "loaded") store.setState({ status: "failed" });
      })
      .finally(() => {
        loading = null;
      });
    return loading;
  }

  return {
    useState: store,
    get: () => store.getState(),
    load,
    /** 打开面板时调: 刚取过就不再取 */
    refresh: () => (store.getState().status === "loaded" && now() - loadedAt < FRESH_MS ? Promise.resolve() : load()),

    /** 加入 / 移出。done 在写完 (或没写成) 时调一次 */
    toggle(id: number, done: (outcome: ToggleOutcome) => void) {
      const row = rowById(id);
      if (!row) return;
      const p = pendingOf(id, row.has);
      p.changedAt = ++clock;
      p.done = done;
      patch(id, { has: !row.has });
      p.write.want(!row.has);
    },

    /** 新建一张并把这部作品放进去。两步都成才算加入; 只成了第一步时片单留在列表里, 没打勾 */
    async create(name: string): Promise<CreateOutcome> {
      let made: Collection;
      try {
        made = await requests.create(name);
      } catch {
        return "failed";
      }
      const p = pendingOf(made.id, false);
      p.changedAt = ++clock;
      store.setState((st) => ({ status: "loaded", rows: [{ ...rowOf(made), has: true }, ...st.rows.filter((r) => r.id !== made.id)] }));
      return new Promise((resolve) => {
        p.created = (outcome) => resolve(outcome === "added" ? "added" : "createdOnly");
        p.write.want(true);
      });
    },
  };
}

export type WorkCollections = ReturnType<typeof createWorkCollections>;

export function collectionRequests(mediaType: MediaType, mediaId: number): CollectionRequests {
  return {
    list: async () => (await listCollections({ mediaType, mediaId })).items,
    create: (name) => createCollection({ name }),
    add: (id) => addCollectionItem(id, mediaType, mediaId),
    remove: (id) => removeCollectionItem(id, mediaType, mediaId),
  };
}
