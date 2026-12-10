// Harness demo page: gives the accessibility gate (axe) a themed screen to check
// until the real screens land in step 2. Strings will move to translation files then.
export function App() {
  return (
    <main className="mx-auto max-w-2xl p-8">
      <h1 className="font-display text-title-1">Rubrel</h1>
      <p className="mt-4 text-muted-foreground">
        Harness demo page: it is used for the accessibility check until the admin screens are ready.
      </p>
      <button type="button" className="mt-6 rounded-sm bg-primary px-4 py-2 text-primary-foreground">
        Create an entry
      </button>
    </main>
  );
}
