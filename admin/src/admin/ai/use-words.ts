import { format, type Values } from "../../i18n";

// The words of what AI may do on the site and what it used (ADR 0098), fetched with that part of the screen.
export const en = {
  tasks: "Tasks",
  "tasks.help":
    "Choose who does each task. A task that is off is offered to nobody. Every result is a suggestion that a person approves.",
  "task.image.alt": "Alternative text of an image",
  "task.entry.summary": "Summary for search engines",
  "task.off": "Off",
  "task.sends.text": "Sends the text of the entry.",
  "task.sends.media": "Sends the image.",
  options: "Options",
  "options.label": "Options of “{task}”",
  model: "Model",
  "model.help": "Empty: the provider's own.",
  length: "Longest answer, in tokens",
  "length.help": "Empty: {count}. Some models use a part of it to reason.",
  temperature: "Temperature",
  "temperature.help": "Empty: the model's own. Many recent models refuse it.",
  effort: "Effort",
  "effort.none": "The model's own",
  "effort.low": "Low",
  "effort.medium": "Medium",
  "effort.high": "High",
  "limit.task": "Tokens a month for this task",
  limits: "Monthly limits",
  "limits.help":
    "A request that could pass a limit is not sent. Limits start again on the first of the month (UTC). Empty: no limit.",
  "limit.tokens": "Tokens a month",
  "limit.amount": "Amount a month",
  currency: "Currency",
  "currency.help": "A code of three letters. Prices and amounts are in it.",
  prices: "Prices",
  "prices.help":
    "What your providers charge for a million tokens. They do not say it themselves: amounts are estimates from these prices.",
  "price.input": "{model}, sent",
  "price.output": "{model}, received",
  marks: "Marks on the site",
  "marks.show": "Tell on public pages what AI wrote",
  "marks.help":
    "Visitors' tools and search engines read it in the page's code. The marks stay in the admin either way.",
  save: "Save tasks and limits",
  saved: "Saved.",
  use: "Use this month",
  "use.empty": "No request this month.",
  "use.task": "Task",
  "use.calls": "Requests",
  "use.tokens": "Tokens",
  "use.cost": "Estimated cost",
  "use.total": "Total",
  jobs: "Latest jobs",
  "jobs.empty": "No job yet.",
  "job.about": "About",
  "job.status": "Status",
  "job.when": "Asked",
  "job.actions": "Actions",
  "job.queued": "Waiting",
  "job.running": "Running",
  "job.done": "Done",
  "job.failed": "Failed",
  "job.cancelled": "Cancelled",
  "job.cancel": "Cancel",
  "job.cancel.label": "Cancel “{task}” for {target}",
};

export type UseWord = keyof typeof en;

export const u = (key: UseWord, values?: Values) => format(en[key], values);
