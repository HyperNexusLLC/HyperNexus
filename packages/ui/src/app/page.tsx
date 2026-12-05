"use client";

import { UnifiedDashboard } from "@/components/UnifiedDashboard";

export default function Home() {
	return <UnifiedDashboard />;
import { redirect } from 'next/navigation';

export default function Home() {
  redirect('/dashboard/ecosystem');
}
