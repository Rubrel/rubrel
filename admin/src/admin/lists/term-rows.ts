import { useEffect, useState } from "react";
import type { Collection, Entry } from "../api";
import { depthsOf } from "../entry/options";
import type { EntryShape } from "../model";
import { nameOf } from "./name";
import { isTerms, usagesOf } from "./terms";

// Spec: F-CONT-06: what the rows of a classification show beyond a content list: how deep a term lies,
// whose child it is, and how many entries point to it.
export type TermsView = {
  depth: (id: string) => number;
  parent: (id: string) => string | undefined;
  // Absent until counted; a list too long to ask for is not counted.
  usage: ReadonlyMap<string, number>;
};

export function useTermsView(
  collection: Collection,
  shape: EntryShape,
  entries: Entry[],
): TermsView | undefined {
  const [usage, setUsage] = useState<ReadonlyMap<string, number>>(new Map());
  const terms = isTerms(collection);
  const ids = entries.map((e) => e.id).join();
  const handle = collection.handle;
  useEffect(() => {
    if (!terms || !ids) return;
    let current = true;
    void usagesOf(
      handle,
      ids.split(","),
      (id, count) => current && setUsage((now) => new Map(now).set(id, count)),
      () => !current,
    );
    return () => {
      current = false;
    };
  }, [terms, handle, ids]);
  if (!terms) return undefined;
  const depth = depthsOf(entries);
  const names = new Map(entries.map((e) => [e.id, nameOf(shape, e)]));
  return {
    depth: (id) => (collection.sort === "tree" ? depth(id) : 0),
    parent: (id) => names.get(String(entries.find((e) => e.id === id)?.data?.parent ?? "")),
    usage,
  };
}
