import type { Metadata } from "next"

import { NodesView } from "@/components/nodes/nodes-view"

export const metadata: Metadata = {
  title: "Nodes",
  description:
    "Servers running the GoPloy agent. One master, the rest connect out to it.",
}

export default function NodesPage() {
  return <NodesView />
}
