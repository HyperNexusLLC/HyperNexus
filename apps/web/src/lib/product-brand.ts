export const productBrand = process.env.NEXT_PUBLIC_HN_EDITION === "tormentnexus"
  ? { name: "TormentNexus", slug: "tormentnexus", mono: "TN" }
  : { name: "HyperNexus", slug: "hypernexus", mono: "HN" };
