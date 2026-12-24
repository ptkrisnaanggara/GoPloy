"use client"

import { useState } from "react"
import { Search } from "lucide-react"

import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"

import { choiceClass } from "./shared"
import {
  COMPOSE_TEMPLATES,
  filterTemplates,
  TEMPLATE_CATEGORIES,
  type TemplateCategory,
} from "./templates"

interface TemplatePickerProps {
  selected: string
  onSelect: (id: string) => void
}

/** The stack templates, narrowed down by a search text and a category. */
export function TemplatePicker({ selected, onSelect }: TemplatePickerProps) {
  const [query, setQuery] = useState("")
  const [category, setCategory] = useState<TemplateCategory | null>(null)
  const matches = filterTemplates(COMPOSE_TEMPLATES, query, category)
  const categories = Object.entries(TEMPLATE_CATEGORIES) as [
    TemplateCategory,
    string,
  ][]

  return (
    <div className="flex flex-col gap-2">
      <div className="relative">
        <Search
          className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          // Enter would submit the form around it.
          onKeyDown={(e) => {
            if (e.key === "Enter") e.preventDefault()
          }}
          placeholder={`Search ${COMPOSE_TEMPLATES.length} templates`}
          aria-label="Search templates"
          autoComplete="off"
          className="pl-8 text-xs"
        />
      </div>
      <fieldset className="m-0 flex min-w-0 flex-wrap gap-1.5 border-0 p-0">
        <legend className="sr-only">Template category</legend>
        {[[null, "All"] as const, ...categories].map(([id, label]) => (
          <button
            key={label}
            type="button"
            aria-pressed={category === id}
            onClick={() => setCategory(id)}
            className={cn(
              "border px-2 py-1 text-xs transition-colors",
              choiceClass(category === id)
            )}
          >
            {label}
          </button>
        ))}
      </fieldset>
      <div className="grid max-h-72 grid-cols-1 gap-2 overflow-y-auto sm:grid-cols-3">
        {matches.map((tmpl) => (
          <button
            key={tmpl.id}
            type="button"
            aria-pressed={selected === tmpl.id}
            onClick={() => onSelect(tmpl.id)}
            className={cn(
              "flex flex-col border p-2.5 text-left transition-colors",
              choiceClass(selected === tmpl.id)
            )}
          >
            <div className="text-xs font-semibold text-foreground">
              {tmpl.title}
            </div>
            <div className="mt-1 line-clamp-2 text-xs text-muted-foreground">
              {tmpl.description}
            </div>
          </button>
        ))}
      </div>
      <output className="block text-xs text-muted-foreground">
        {matches.length === 0
          ? "No template matches. For another stack, replace the Compose file below with your own."
          : `${matches.length} of ${COMPOSE_TEMPLATES.length} templates`}
      </output>
    </div>
  )
}
