'use client';
import { useRouter } from 'next/navigation';
import { useEffect } from 'react';

export default function RedirectPage() {
    const router = useRouter();
    useEffect(() => {
        router.replace('/dashboard#health-metrics');
        router.replace('/dashboard?tab=home');
    }, [router]);
    return null;
}
