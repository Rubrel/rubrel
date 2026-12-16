import { Tabs as TabsPrimitive } from "@base-ui/react/tabs";
import { cn } from "cn";

// shadcn's line tabs on the theme's tokens; the arrow keys, Home and End move and select.
function Tabs({ className, ...props }: TabsPrimitive.Root.Props) {
  return <TabsPrimitive.Root data-slot="tabs" className={cn("flex flex-col", className)} {...props} />;
}

function TabsList({ className, ...props }: TabsPrimitive.List.Props) {
  return (
    <TabsPrimitive.List
      data-slot="tabs-list"
      activateOnFocus
      className={cn("mb-2 flex gap-1 border-b", className)}
      {...props}
    />
  );
}

function TabsTrigger({ className, ...props }: TabsPrimitive.Tab.Props) {
  return (
    <TabsPrimitive.Tab
      data-slot="tabs-trigger"
      className={cn(
        "-mb-px inline-flex min-h-9 flex-1 items-center justify-center gap-2 rounded-t-sm border-b-2 border-transparent px-3 text-sm font-medium text-muted-foreground -outline-offset-2 hover:bg-muted hover:text-foreground data-active:border-primary data-active:text-foreground",
        className,
      )}
      {...props}
    />
  );
}

const TabsContent = (props: TabsPrimitive.Panel.Props) => (
  <TabsPrimitive.Panel data-slot="tabs-content" {...props} />
);

export { Tabs, TabsContent, TabsList, TabsTrigger };
