import { useLoad } from "../load";
import { Heading, Pending } from "../ui";
import { dateTime, getUser } from "./api";
import { m } from "./messages";
import { SignInCredentials } from "./SignInCredentials";
import { Tokens } from "./Tokens";
import { NameForm } from "./UserScreen";

export default function ProfileScreen() {
  const me = useLoad("me", () => getUser("me"));
  return (
    <>
      <Heading>{m("profile.title")}</Heading>
      {!me.data ? (
        <Pending load={me} />
      ) : (
        <>
          <p className="font-mono text-xs font-normal text-muted-foreground">{me.data.email}</p>
          <p>
            {me.data.roles.length
              ? m("profile.roles", { roles: me.data.roles.join(", ").replaceAll("_", " ") })
              : m("profile.noRoles")}
          </p>
          {me.data.invited_until && (
            <p role="note">{m("profile.pendingCode", { date: dateTime(me.data.invited_until) })}</p>
          )}
          <NameForm user={me.data} onSaved={() => void getUser("me").then(me.set)} />
          <Tokens user="me" own />
          <SignInCredentials user="me" own />
        </>
      )}
    </>
  );
}
