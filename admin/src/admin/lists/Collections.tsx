import { buttonVariants } from "@/components/ui/button-variants";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { m } from "../messages";
import { href } from "../router";
import { SORTS } from "../sorts";
import { Pending, TableCard, EmptyState } from "../ui";
import { l } from "./words";
import { PageHead } from "./PageHead";

const sortName = (sort: string) => {
  const key = SORTS[sort];
  return key ? m(key) : sort;
};

export default function Collections({ canCreate }: { canCreate: boolean }) {
  const load = useLoad("collections", () =>
    // Menus and global content have screens of their own.
    request<{ collections: Collection[] }>("GET", "/collections").then((body) =>
      body.collections.filter((c) => !c.kind),
    ),
  );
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
      ) : load.data.length === 0 ? (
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
              {load.data.map((c) => (
                <TableRow key={c.handle}>
                  <TableHead scope="row">
                    <a href={href.entries(c.handle)}>{c.name}</a>
                    <span className="block text-xs font-normal text-muted-foreground">{c.handle}</span>
                  </TableHead>
                  <TableCell className="font-mono text-xs font-normal text-muted-foreground">
                    {c.url_pattern}
                  </TableCell>
                  <TableCell>
                    {sortName(c.sort)}
                    {c.classification && (
                      <span className="block text-xs font-normal text-muted-foreground">
                        {l("collections.terms")}
                      </span>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
    </>
  );
}
