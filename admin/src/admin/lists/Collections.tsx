import { buttonVariants } from "@/components/ui/button-variants";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { TagsIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { href } from "../router";
import { SORTS } from "../sorts";
import { Pending, TableCard, EmptyState } from "../ui";
import { l } from "./words";
import { PageHead } from "./PageHead";
import { countTerms, isTerms, isTreeOfTerms } from "./terms";

const sortName = (sort: string) => {
  const key = SORTS[sort];
  return key ? m(key) : sort;
};

function Content({ list }: { list: Collection[] }) {
  return (
    <TableCard>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{m("common.name")}</TableHead>
            <TableHead scope="col">{m("collections.url")}</TableHead>
            <TableHead scope="col">{m("collections.sort")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((c) => (
            <TableRow key={c.handle}>
              <TableHead scope="row">
                <a href={href.entries(c.handle)}>{c.name}</a>
                <span className="block text-xs font-normal text-muted-foreground">{c.handle}</span>
              </TableHead>
              <TableCell className="font-mono text-xs font-normal text-muted-foreground">
                {c.url_pattern}
              </TableCell>
              <TableCell>{sortName(c.sort)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

// How many terms each classification holds, asked once the list is on screen.
function useTermCounts(list: Collection[]) {
  const [counts, setCounts] = useState<Record<string, { count: number; more: boolean }>>({});
  const handles = list.map((c) => c.handle).join();
  useEffect(() => {
    let current = true;
    for (const handle of handles.split(",").filter(Boolean)) {
      countTerms(handle).then(
        (found) => current && setCounts((now) => ({ ...now, [handle]: found })),
        // A count that cannot be had is left out.
        () => undefined,
      );
    }
    return () => {
      current = false;
    };
  }, [handles]);
  return counts;
}

function countText(found?: { count: number; more: boolean }) {
  if (!found) return "";
  if (found.count === 1 && !found.more) return l("collections.termOne");
  return l("collections.termCount", { count: `${found.count}${found.more ? "+" : ""}` });
}

function Classifications({ list }: { list: Collection[] }) {
  const counts = useTermCounts(list);
  return (
    <TableCard>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{m("common.name")}</TableHead>
            <TableHead scope="col">{l("collections.kind")}</TableHead>
            <TableHead scope="col">{l("collections.terms")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((c) => (
            <TableRow key={c.handle}>
              <TableHead scope="row">
                <a href={href.entries(c.handle)}>
                  <TagsIcon
                    aria-hidden="true"
                    className="mr-2 inline size-4 align-text-bottom text-muted-foreground"
                  />
                  {c.name}
                </a>
                <span className="block text-xs font-normal text-muted-foreground">{c.handle}</span>
              </TableHead>
              <TableCell>{l(isTreeOfTerms(c) ? "collections.kind.tree" : "collections.kind.flat")}</TableCell>
              <TableCell>{countText(counts[c.handle])}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

export default function Collections({ canCreate }: { canCreate: boolean }) {
  const load = useLoad("collections", () =>
    // Menus and global content have screens of their own.
    request<{ collections: Collection[] }>("GET", "/collections").then((body) =>
      body.collections.filter((c) => !c.kind),
    ),
  );
  const all = load.data ?? [];
  const content = all.filter((c) => !isTerms(c));
  const terms = all.filter(isTerms);
  return (
    <>
      <PageHead
        title={l("collections.title")}
        hint={l("collections.hint")}
        count={load.data && l("collections.count", { count: load.data.length })}
      >
        {canCreate && (
          <a href={href.newCollection} className={buttonVariants()}>
            {m("collections.new")}
          </a>
        )}
      </PageHead>
      {!load.data ? (
        <Pending load={load} />
      ) : all.length === 0 ? (
        <EmptyState
          action={
            canCreate && (
              <a href={href.newCollection} className={buttonVariants({ variant: "outline" })}>
                {l("collections.first")}
              </a>
            )
          }
        >
          {l("collections.empty")}
        </EmptyState>
      ) : (
        <>
          {content.length > 0 && (
            <>
              {terms.length > 0 && <h2 id="content-collections">{l("collections.content")}</h2>}
              <Content list={content} />
            </>
          )}
          {terms.length > 0 && (
            <>
              <h2 id="classifications">{l("collections.classifications")}</h2>
              <p className="text-muted-foreground">{l("collections.classifications.hint")}</p>
              <Classifications list={terms} />
            </>
          )}
        </>
      )}
    </>
  );
}
