import { cn } from "@/lib/utils";

/**
 * The tinted band at the top of every page. It bleeds out of the page's own
 * padding (p-5 / lg:p-8) so the section colour runs edge to edge under the
 * phone's top bar, and ends in the rounded top of the content sheet.
 */
export default function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <header
      className={cn(
        "relative -mx-5 -mt-5 bg-section px-5 pt-1 pb-9 text-section-foreground lg:-mx-8 lg:-mt-8 lg:px-8 lg:pt-8",
        className,
      )}
    >
      <div className="flex flex-wrap items-end justify-between gap-x-4 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-[2.25rem] leading-[1.1] font-extrabold tracking-[-0.02em] text-balance lg:text-[2.5rem]">
            {title}
          </h1>
          {description && (
            <p className="mt-1.5 max-w-[65ch] text-base font-medium text-section-muted">{description}</p>
          )}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
      <div aria-hidden className="absolute inset-x-0 bottom-0 h-6 rounded-t-3xl bg-background" />
    </header>
  );
}
