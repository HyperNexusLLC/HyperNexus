import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

const buttonVariants = cva(
    // §3A: disabled:pointer-events-none is the stock shadcn value and it is
    // wrong for us — it blocks the hover that would show a tooltip explaining
    // WHY the control is disabled. The native `disabled` attribute already
    // prevents clicks and keyboard activation, so we re-enable pointer events
    // purely to make the reason hoverable.
    "inline-flex items-center justify-center whitespace-nowrap rounded-md text-sm font-medium ring-offset-background transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:pointer-events-auto disabled:opacity-50",
    {
        variants: {
            variant: {
                default: "bg-primary text-primary-foreground hover:bg-primary/90",
                destructive:
                    "bg-destructive text-destructive-foreground hover:bg-destructive/90",
                outline:
                    "border border-input bg-background hover:bg-accent hover:text-accent-foreground",
                secondary:
                    "bg-secondary text-secondary-foreground hover:bg-secondary/80",
                ghost: "hover:bg-accent hover:text-accent-foreground",
                link: "text-primary underline-offset-4 hover:underline",
            },
            size: {
                default: "h-10 px-4 py-2",
                sm: "h-9 rounded-md px-3",
                lg: "h-11 rounded-md px-8",
                icon: "h-10 w-10",
            },
        },
        defaultVariants: {
            variant: "default",
            size: "default",
        },
    }
)

export interface ButtonProps
    extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
    asChild?: boolean
    /**
     * Why this control is disabled and how to enable it.
     *
     * Rendered as a hover tooltip AND as sr-only text, because a tooltip
     * alone is invisible to screen-reader users. Only attached while the
     * button is actually disabled — a reason on an enabled button is noise.
     */
    disabledReason?: string
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
    (
        {
            className,
            variant,
            size,
            asChild = false,
            disabledReason,
            disabled,
            children,
            title,
            "aria-describedby": describedBy,
            ...props
        },
        ref
    ) => {
        // Hook must run unconditionally; the id is only used when needed.
        const autoId = React.useId()
        const active = Boolean(disabled && disabledReason)
        const reasonId = active ? `btn-reason-${autoId}` : undefined

        const Comp = asChild ? Slot : "button"

        return (
            <Comp
                className={cn(buttonVariants({ variant, size, className }))}
                ref={ref}
                disabled={disabled}
                title={active ? disabledReason : title}
                // Join id refs with a space. Do NOT use cn() here — it is a
                // class-name merger and tailwind-merge will mangle bare ids.
                aria-describedby={[reasonId, describedBy].filter(Boolean).join(" ") || undefined}
                {...props}
            >
                {children}
                {/* asChild delegates its single child to the Slot, so adding a
                    sibling here would corrupt the rendered element. */}
                {active && !asChild ? (
                    <span id={reasonId} className="sr-only">
                        {disabledReason}
                    </span>
                ) : null}
            </Comp>
        )
    }
)
Button.displayName = "Button"

export { Button, buttonVariants }