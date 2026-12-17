import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { t } from "../seo-messages";
import { Pending, Problems, TextField, EmptyState, TableCard } from "../ui";

// Spec: F-SEO-01, ADR-0051: the old addresses of the site and where they lead. Renaming a published entry
// adds one by itself.

type Redirect = { id: string; from: string; to: string; status: number; automatic: boolean };

function NewRedirect({ onAdded }: { onAdded: (redirect: Redirect) => void }) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [status, setStatus] = useState(301);
  const [error, setError] = useState<unknown>(null);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request<Redirect>("POST", "/redirects", { from, to, status }).then((added) => {
      setFrom("");
      setTo("");
      onAdded(added);
    }, setError);
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-labelledby="add-redirect"
    >
      <h2 id="add-redirect">{t("redirects.add")}</h2>
      <TextField
        label={t("redirects.from")}
        help={t("redirects.from.help")}
        required
        value={from}
        onValue={setFrom}
      />
      <TextField
        label={t("redirects.to")}
        help={t("redirects.to.help")}
        required
        value={to}
        onValue={setTo}
      />
      <Label className="flex flex-col gap-1.5">
        {t("redirects.status")}
        <NativeSelect className="w-full" value={status} onChange={(e) => setStatus(Number(e.target.value))}>
          <NativeSelectOption value={301}>{t("redirects.301")}</NativeSelectOption>
          <NativeSelectOption value={302}>{t("redirects.302")}</NativeSelectOption>
        </NativeSelect>
      </Label>
      <Button variant="outline" type="submit">
        {t("redirects.add")}
      </Button>
      <Problems error={error} />
    </form>
  );
}

function RedirectTable({ all, onDelete }: { all: Redirect[]; onDelete: (redirect: Redirect) => void }) {
  if (all.length === 0) return <EmptyState>{t("redirects.empty")}</EmptyState>;
  return (
    <TableCard role="group" aria-label={t("redirects.title")} tabIndex={0}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{t("redirects.from")}</TableHead>
            <TableHead scope="col">{t("redirects.to")}</TableHead>
            <TableHead scope="col">{t("redirects.status")}</TableHead>
            <TableHead scope="col">{t("redirects.origin")}</TableHead>
            <TableHead scope="col">{t("redirects.action")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {all.map((redirect) => (
            <TableRow key={redirect.id}>
              <TableHead scope="row">{redirect.from}</TableHead>
              <TableCell>{redirect.to}</TableCell>
              <TableCell>{redirect.status}</TableCell>
              <TableCell>{redirect.automatic ? t("redirects.automatic") : t("redirects.manual")}</TableCell>
              <TableCell>
                <Button
                  variant="ghost"
                  type="button"

                  aria-label={t("redirects.deleteFrom", { from: redirect.from })}
                  onClick={() => onDelete(redirect)}
                >
                  {t("redirects.delete")}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

function RedirectList({ initial }: { initial: Redirect[] }) {
  const [all, setAll] = useState(initial);
  const [error, setError] = useState<unknown>(null);
  const remove = (gone: Redirect) => {
    setError(null);
    request("DELETE", `/redirects/${encodeURIComponent(gone.id)}`).then(() => {
      setAll((now) => now.filter((redirect) => redirect.id !== gone.id));
      // The button that had the focus is gone with its row.
      document.querySelector<HTMLElement>("[data-screen-title]")?.focus();
    }, setError);
  };
  return (
    <>
      <p className="text-muted-foreground">{t("redirects.help")}</p>
      <RedirectTable all={all} onDelete={remove} />
      <Problems error={error} />
      <NewRedirect onAdded={(added) => setAll((now) => [added, ...now])} />
    </>
  );
}

export default function RedirectsScreen() {
  const loaded = useLoad("redirects", () => request<{ redirects: Redirect[] }>("GET", "/redirects"));
  return loaded.data ? <RedirectList initial={loaded.data.redirects} /> : <Pending load={loaded} />;
}
