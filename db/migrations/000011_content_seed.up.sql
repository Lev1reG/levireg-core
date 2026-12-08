INSERT INTO content.hero (phrases, description) VALUES (
    ARRAY['Software Engineer', 'Low-Level MLSys Optimization', 'High-Throughput Backend Architecture', 'Distributed Systems & Runtimes', 'Performance & Compute Efficiency'],
    'Systems-minded Software Engineer focused on reliable backend architecture & low-level MLSys optimization, from high-throughput APIs to GPU runtimes.'
);

INSERT INTO content.work_experiences (sort_position, company, position, period, description, link, employment_type) VALUES
(1, 'ArachnoVa', 'Full Stack Developer', 'December 2023 - Present',
 $d$ArachnoVa is a community-based business by DTETI FT UGM (Department of Electrical Engineering and Information Engineering, Faculty of Engineering, University of Gadjah Mada) students which offers web design and development services to the customers. Here, I'm tasked with developing and designing various web projects, utilizing expertise in both front-end and back-end technologies.$d$,
 'https://www.arachnova.id/', 'Freelance'),
(2, 'Kolosal.ai', 'Software Engineer', 'February 2026 - June 2026',
 $d$- Built a PDF-to-JSON document structuring pipeline for automated information extraction, alongside the full backend architecture for an SAT test-taking platform. Focused on reliable data processing, clean API design, and scalable backend patterns. - Built an automated document intelligence pipeline converting unstructured PDFs into structured JSON, enabling downstream processing at scale.
- Designed and implemented the backend architecture for an SAT test-taking application, handling user sessions, test logic, and data persistence.
- Delivered clean, maintainable systems with a focus on reliable data processing and robust API design.$d$,
 'https://www.kolosal.ai/', 'Full-Time'),
(3, 'VhiWEB', 'Backend Developer', 'January 2025 - February 2025',
 'Developed and enhanced the event management and RSVP system of Munio (Community Platform), digital product of VhiWEB',
 'https://vhiweb.com', 'Internship'),
(4, 'GAMAFORCE UGM', 'Lead Programmer', 'December 2024 - December 2025',
 'As part of a new term in GAMAFORCE, I have been promoted to Lead Programmer, where I lead and coordinate the programming division in preparation for the Kontes Robot Terbang Indonesia (KRTI) 2025. My role involves guiding fellow programmers, maintaining development progress',
 'https://www.linkedin.com/company/gamaforce-ugm/', 'Contract'),
(5, 'GAMAFORCE UGM', 'Hardware Programmer', 'December 2023 - December 2024',
 'I joined at Khageswara, Propulsion System Subteam. In this subteam, I focused to research on Electronic Speed Control Controller. An Electronic Speed Controller (ESC) in a UAV manages and regulates the speed of the electric motor driving the propellers.',
 'https://www.linkedin.com/company/gamaforce-ugm/', 'Contract'),
(6, 'Universitas Gadjah Mada', 'Single Variable Calculus Tutorial Assistant', 'August 2023 - December 2023',
 'As a Tutorial Assistant, I help the students who take this course to more understand and be ready for exams.',
 'https://sarjana.jteti.ugm.ac.id/', 'Part-Time');

INSERT INTO content.education (sort_position, university, degree, period, link) VALUES
(1, 'Universitas Gadjah Mada', 'Bachelor''s degree in Information Engineering', '2022 - 2026 (Expected)', 'https://ugm.ac.id/id/prodi/teknologi-informasi/');

INSERT INTO content.projects (sort_position, title, description, link, technologies) VALUES
(1, 'Legal Kreatif', 'Website for promoting Legal Kreatif services', 'https://www.legalkreatif.id/',
 ARRAY['Next.js', 'Sanity', 'Tailwind CSS', 'Express.js', 'MongoDB']),
(2, 'Management''s Event 19', 'Website for promoting & competition registration of Management''s Event held by FEB UGM', 'https://www.meugm.com/',
 ARRAY['Vite', 'React.js', 'TypeScript', 'Tailwind CSS', 'Express.js', 'Midtrans']),
(3, 'Lustrum DTETI XII', 'Website of Lustrum DTETI, celebration of the 5th Anniversary of the Department of Electrical Engineering and Information Technology, Faculty of Engineering, Universitas Gadjah Mada.', NULL,
 ARRAY['Next.js', 'Tailwind CSS']),
(4, 'PT Difa Mahakarya', 'Company website (PT Difa Mahakarya) that showcasing one of their product called Difa Soil Stabilizer', 'https://difa.co/',
 ARRAY['Next.js', 'TypeScript', 'Tailwind CSS', 'Leaflet', 'Strapi']),
(5, 'KairosAI', 'KairosAI is a web-based scheduling assistant that leverages artificial intelligence to simplify and automate event planning. ', 'https://github.com/Lev1reG/KairosAI',
 ARRAY['Vite', 'React.js', 'Docker', 'Go-Chi', 'Tailwind CSS', 'PostgreSQL']),
(6, 'dApp Voting', 'Decentralized voting application to ensure transparency & immutability', 'https://github.com/Lev1reG/system-dapp-voting',
 ARRAY['Next.js', 'Tailwind CSS', 'shadcn/ui', 'TypeScript', 'Wagmi', 'RainbowKit', 'Express.js', 'Solidity', 'Foundry']),
(7, 'Pokegama', 'Mobile app for tracking UGM''s facilities', 'https://github.com/Lev1reG/Pokegama',
 ARRAY['Kotlin', 'Firebase', 'Mapbox']),
(8, 'Booknest', 'Web application for managing & borrowing book collections', 'https://fe-final-project-paw10.vercel.app/',
 ARRAY['Next.js', 'Tailwind CSS', 'Express.js', 'MongoDB']),
(9, 'LaLoChain', 'Decentralized real-world asset (RWA) tokenization platform focused on landlord-tenancy revenue, particularly for properties like hotels and rentals.', 'https://github.com/ChaiNova-id/Web-LaLoChain',
 ARRAY['Next.js', 'Tailwind CSS', 'TypeScript', 'Ethers.js', 'Solidity', 'Foundry']);

INSERT INTO content.milestones (sort_position, title, description, period) VALUES
(1, 'Launched Personal Website', 'Created a personal website to showcase my journey, skills, and projects.', 'July 2025');
